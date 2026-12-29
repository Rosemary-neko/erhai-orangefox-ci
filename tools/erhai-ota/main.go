// erhai-ota: OrangeFox online updater for OnePlus Pad 2 Pro (OPD2413 / erhai).
// Queries the official ColorOS/OnePlus OTA service (update/v5), downloads the
// full OTA package to /sdcard/Download/erhai-ota, verifies its MD5, then asks
// the running OrangeFox GUI (via the ORS command FIFO) to install it.
package main

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultBase   = "https://component-ota-cn.allawntech.com"
	defaultModel  = "OPD2413"
	defaultOTA    = "OPD2413_11.F.01_0001_197001010000"
	defaultNV     = "10010111"
	defaultUserID = "oplus-ota|16001011"
	ua            = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"
)

// OPPO/OnePlus OTA v5 RSA public key (CN).
const publicKeyCN = `MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEApXYGXQpNL7gmMzzvajHa
oZIHQQvBc2cOEhJc7/tsaO4sT0unoQnwQKfNQCuv7qC1Nu32eCLuewe9LSYhDXr9
KSBWjOcCFXVXteLO9WCaAh5hwnUoP/5/Wz0jJwBA+yqs3AaGLA9wJ0+B2lB1vLE4
FZNE7exUfwUc03fJxHG9nCLKjIZlrnAAHjRCd8mpnADwfkCEIPIGhnwq7pdkbamZ
coZfZud1+fPsELviB9u447C6bKnTU4AaMcR9Y2/uI6TJUTcgyCp+ilgU0JxemrSI
PFk3jbCbzamQ6Shkw/jDRzYoXpBRg/2QDkbq+j3ljInu0RHDfOeXf3VBfHSnQ66H
CwIDAQAB`

var logFile *os.File

func logf(format string, a ...interface{}) {
	msg := fmt.Sprintf("[%s] ", time.Now().Format("15:04:05")) + fmt.Sprintf(format, a...)
	fmt.Println(msg)
	if logFile != nil {
		fmt.Fprintln(logFile, msg)
	}
}

func exit(code int, format string, a ...interface{}) {
	logf(format, a...)
	if logFile != nil {
		logFile.Close()
	}
	os.Exit(code)
}

// ---- OrangeFox console helper -------------------------------------------
// The GUI watches /system/bin/orsin. We only need to write the command there;
// the GUI executes it in its background action thread.
func orsInstall(zipPath string) error {
	f, err := os.OpenFile("/system/bin/orsin", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("install " + zipPath + "\n")
	return err
}

// ---- OTA protocol -------------------------------------------------------

type protectedKeyMessage struct {
	SCENE1 struct {
		ProtectedKey   string `json:"protectedKey"`
		Version        string `json:"version"`
		NegotiationVer string `json:"negotiationVersion"`
	} `json:"SCENE_1"`
}

type encryptedEnvelope struct {
	Cipher string `json:"cipher"`
	IV     string `json:"iv"`
}

type otaResponse struct {
	ResponseCode int             `json:"responseCode"`
	ErrMsg       string          `json:"errMsg"`
	Body         json.RawMessage `json:"body"`
}

type otaPacket struct {
	Size      string `json:"size"`
	MD5       string `json:"md5"`
	URL       string `json:"url"`
	ManualURL string `json:"manualUrl"`
}

type otaComponent struct {
	ComponentName    string    `json:"componentName"`
	ComponentVersion string    `json:"componentVersion"`
	ComponentPackets otaPacket `json:"componentPackets"`
}

type otaResult struct {
	Components    []otaComponent `json:"components"`
	VersionName   string         `json:"versionName"`
	OtaVersion    string         `json:"otaVersion"`
	AndroidVer    string         `json:"androidVersion"`
	SecurityPatch string         `json:"securityPatch"`
	Size          int64          `json:"-"`
}

func randBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	return b, err
}

// queryOTA performs the v5 handshake and returns the decrypted response.
func queryOTA(client *http.Client, base, model, otaVersion, mode, nvCarrier string) (*otaResult, error) {
	pubDER, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(publicKeyCN, "\n", ""))
	if err != nil {
		return nil, err
	}
	pubAny, err := x509.ParsePKIXPublicKey(pubDER)
	if err != nil {
		return nil, err
	}
	pub, ok := pubAny.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("OTA public key is not RSA")
	}

	key, err := randBytes(32)
	if err != nil {
		return nil, err
	}
	iv, err := randBytes(16)
	if err != nil {
		return nil, err
	}

	keyB64 := base64.StdEncoding.EncodeToString(key)
	encKey, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, pub, []byte(keyB64), nil)
	if err != nil {
		return nil, err
	}

	var pkm protectedKeyMessage
	pkm.SCENE1.ProtectedKey = base64.StdEncoding.EncodeToString(encKey)
	pkm.SCENE1.Version = fmt.Sprintf("%d", (time.Now().Unix()+86400)*1_000_000_000)
	pkm.SCENE1.NegotiationVer = "1615879139745"
	pkmJSON, _ := json.Marshal(pkm)

	deviceID := strings.Repeat("0", 64)
	inner := map[string]interface{}{
		"mode":     "0",
		"time":     time.Now().UnixMilli(),
		"isRooted": "0",
		"isLocked": true,
		"type":     "0",
		"deviceId": deviceID,
		"opex":     map[string]interface{}{"check": true},
	}
	innerJSON, _ := json.Marshal(inner)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	ctr := cipher.NewCTR(block, iv)
	cipherText := make([]byte, len(innerJSON))
	ctr.XORKeyStream(cipherText, innerJSON)

	env := encryptedEnvelope{
		Cipher: base64.StdEncoding.EncodeToString(cipherText),
		IV:     base64.StdEncoding.EncodeToString(iv),
	}
	envJSON, _ := json.Marshal(env)
	payload, _ := json.Marshal(map[string]string{"params": string(envJSON)})

	req, err := http.NewRequest("POST", base+"/update/v5", strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("language", "zh-CN")
	req.Header.Set("androidVersion", "unknown")
	req.Header.Set("colorOSVersion", "unknown")
	req.Header.Set("romVersion", "unknown")
	req.Header.Set("otaVersion", otaVersion)
	req.Header.Set("model", model)
	req.Header.Set("mode", mode)
	req.Header.Set("nvCarrier", nvCarrier)
	req.Header.Set("infVersion", "1")
	req.Header.Set("version", "2")
	req.Header.Set("deviceId", deviceID)
	req.Header.Set("protectedKey", string(pkmJSON))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var outer otaResponse
	if err := json.Unmarshal(raw, &outer); err != nil {
		return nil, fmt.Errorf("bad OTA response: %s", string(raw))
	}
	if outer.ResponseCode != 200 {
		return nil, fmt.Errorf("OTA server: code=%d msg=%s", outer.ResponseCode, outer.ErrMsg)
	}

	// body may be a JSON string or a JSON object
	bodyBytes := outer.Body
	var bodyStr string
	if err := json.Unmarshal(bodyBytes, &bodyStr); err == nil {
		bodyBytes = []byte(bodyStr)
	}
	var env2 encryptedEnvelope
	if err := json.Unmarshal(bodyBytes, &env2); err != nil {
		return nil, fmt.Errorf("bad encrypted body: %v", err)
	}
	iv2, err := base64.StdEncoding.DecodeString(env2.IV)
	if err != nil {
		return nil, err
	}
	ct2, err := base64.StdEncoding.DecodeString(env2.Cipher)
	if err != nil {
		return nil, err
	}
	dec := cipher.NewCTR(block, iv2)
	plain := make([]byte, len(ct2))
	dec.XORKeyStream(plain, ct2)

	var res otaResult
	if err := json.Unmarshal(plain, &res); err != nil {
		return nil, fmt.Errorf("bad OTA payload: %v", err)
	}
	return &res, nil
}

// resolveDownload turns a downloadCheck URL into a direct CDN URL.
func resolveDownload(client *http.Client, rawURL string) (string, error) {
	if !strings.Contains(rawURL, "/downloadCheck") {
		return rawURL, nil
	}
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("userId", defaultUserID)
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "*/*")
	noRedirect := &http.Client{
		Transport: client.Transport,
		Timeout:   client.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if loc := resp.Header.Get("Location"); loc != "" && resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return loc, nil
	}
	return rawURL, nil
}

func pickComponent(res *otaResult, name string) (*otaComponent, error) {
	if len(res.Components) == 0 {
		return nil, errors.New("OTA response has no components")
	}
	if name != "" {
		for i := range res.Components {
			if res.Components[i].ComponentName == name {
				return &res.Components[i], nil
			}
		}
		return nil, fmt.Errorf("component %q not found", name)
	}
	for i := range res.Components {
		if res.Components[i].ComponentName == "my_manifest" {
			return &res.Components[i], nil
		}
	}
	return &res.Components[0], nil
}

func humanSize(n int64) string {
	f := float64(n)
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GiB", f/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.2f MiB", f/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.2f KiB", f/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

// downloadFile downloads url to dst with progress logging and MD5 checking.
func downloadFile(client *http.Client, rawURL, dst, expectMD5 string) error {
	tmp := dst + ".part"
	_ = os.Remove(tmp)
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		f.Close()
		return err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("download HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	h := md5.New()
	w := io.MultiWriter(f, h)
	buf := make([]byte, 1<<20)
	var done int64
	last := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return werr
			}
			done += int64(n)
			if time.Since(last) > 5*time.Second {
				if total > 0 {
					logf("downloaded %s / %s (%.1f%%)", humanSize(done), humanSize(total), 100*float64(done)/float64(total))
				} else {
					logf("downloaded %s", humanSize(done))
				}
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return rerr
		}
	}
	f.Sync()
	f.Close()

	got := hex.EncodeToString(h.Sum(nil))
	if expectMD5 != "" && !strings.EqualFold(got, expectMD5) {
		os.Remove(tmp)
		return fmt.Errorf("MD5 mismatch: got %s, expected %s", got, expectMD5)
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	logf("download complete: %s (%s, md5=%s)", dst, humanSize(done), got)
	return nil
}

func main() {
	var (
		model    = flag.String("model", defaultModel, "device model code")
		otaVer   = flag.String("ota-version", defaultOTA, "current OTA version to query from")
		mode     = flag.String("mode", "manual", "manual or taste")
		nv       = flag.String("nv", defaultNV, "nvCarrier")
		compName = flag.String("component", "my_manifest", "component to download")
		base     = flag.String("base-url", defaultBase, "OTA service base URL")
		outDir   = flag.String("out", "/sdcard/Download/erhai-ota", "output directory")
		noFlash  = flag.Bool("no-flash", false, "download only, do not install")
		list     = flag.Bool("list", false, "list component info and exit")
		probe    = flag.Bool("probe", false, "probe download URL only")
		logPath  = flag.String("log", "/tmp/recovery.log", "log file (appended; shown in OrangeFox console)")
	)
	flag.Parse()

	var err error
	logFile, err = os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		defer logFile.Close()
	}

	logf("erhai-ota start: model=%s otaVersion=%s mode=%s", *model, *otaVer, *mode)

	client := &http.Client{Timeout: 60 * time.Second}

	res, err := queryOTA(client, *base, *model, *otaVer, *mode, *nv)
	if err != nil {
		exit(1, "OTA query failed: %v", err)
	}
	logf("OTA: %s -> %s (Android %s, patch %s)", *otaVer, res.VersionName, res.AndroidVer, res.SecurityPatch)

	comp, err := pickComponent(res, *compName)
	if err != nil {
		exit(1, "component selection failed: %v", err)
	}
	rawURL := comp.ComponentPackets.ManualURL
	if rawURL == "" {
		rawURL = comp.ComponentPackets.URL
	}
	if rawURL == "" {
		exit(1, "no download URL in component %s", comp.ComponentName)
	}
	var size int64
	fmt.Sscanf(comp.ComponentPackets.Size, "%d", &size)
	logf("component %s: %s, md5=%s", comp.ComponentName, humanSize(size), comp.ComponentPackets.MD5)

	if *list {
		fmt.Printf("version=%s\notaVersion=%s\nandroid=%s\npatch=%s\ncomponent=%s\nsize=%d\nmd5=%s\nurl=%s\n",
			res.VersionName, res.OtaVersion, res.AndroidVer, res.SecurityPatch,
			comp.ComponentName, size, comp.ComponentPackets.MD5, rawURL)
		return
	}

	directURL, err := resolveDownload(client, rawURL)
	if err != nil {
		exit(1, "downloadCheck failed: %v", err)
	}
	logf("direct URL resolved")

	if *probe {
		req, _ := http.NewRequest("GET", directURL, nil)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Range", "bytes=0-1048575")
		resp, err := client.Do(req)
		if err != nil {
			exit(1, "probe failed: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		logf("probe: HTTP %d, %d bytes, content-range=%s", resp.StatusCode, len(b), resp.Header.Get("Content-Range"))
		return
	}

	if err := os.MkdirAll(*outDir, 0755); err != nil {
		exit(1, "cannot create %s: %v", *outDir, err)
	}
	fileName := fmt.Sprintf("OPD2413_%s.zip", strings.ReplaceAll(res.VersionName, "/", "_"))
	fileName = strings.NewReplacer("(", "_", ")", "", " ", "_").Replace(fileName)
	dst := filepath.Join(*outDir, fileName)

	if _, err := os.Stat(dst); err == nil {
		logf("already downloaded: %s", dst)
	} else {
		logf("downloading to %s", dst)
		if err := downloadFile(client, directURL, dst, comp.ComponentPackets.MD5); err != nil {
			exit(1, "download failed: %v", err)
		}
	}

	if *noFlash {
		logf("download only; skipping install")
		return
	}

	logf("requesting OrangeFox install of %s", dst)
	if err := orsInstall(dst); err != nil {
		exit(1, "could not talk to OrangeFox FIFO: %v", err)
	}
	logf("install request sent")
}

// keep bufio/url imports if needed by future revisions
var _ = bufio.NewReader
var _ = url.Parse
var _ = pem.Decode
