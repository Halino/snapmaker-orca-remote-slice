// With -out, Snapmaker Orca owns the preview and reads progress on stdout.
package main

import (
	"archive/zip"
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var stages = map[string]string{
	"Loading files":                  "Lettura del progetto",
	"Start to load files":            "Lettura del progetto",
	"Loading files finished":         "Progetto caricato",
	"Prepare slicing":                "Preparazione del piatto",
	"Slicing begins":                 "Avvio dello slicing",
	"Generating walls":               "Generazione delle pareti",
	"Generating infill regions":      "Calcolo delle aree di riempimento",
	"Generating infill toolpath":     "Calcolo dei percorsi di riempimento",
	"Checking support necessity":     "Verifica dei supporti",
	"Generating support":             "Generazione dei supporti",
	"Generating skirt & brim":        "Generazione di skirt e brim",
	"Detect overhangs for auto-lift": "Analisi delle sporgenze",
	"Optimizing toolpath":            "Ottimizzazione dei percorsi",
	"Generating G-code":              "Generazione del G-code",
	"Slicing finished":               "Slicing completato",
	"Generate thumbnails":            "Generazione delle miniature",
	"Exporting 3mf":                  "Esportazione del 3MF",
	"All done, Success":              "Risultato pronto",
}

func progress(code int, header textproto.MIMEHeader) error {
	var update struct {
		Percent    int
		Stage      string
		RAM, Limit int64
		Cores      *float64
	}
	if code != http.StatusProcessing || json.Unmarshal([]byte(header.Get("X-Orca-Progress")), &update) != nil ||
		update.Percent < 0 || update.Percent > 100 || update.Stage == "" {
		return nil
	}
	stage := stages[update.Stage]
	if stage == "" {
		stage = strings.Join(strings.Fields(update.Stage), " ")
	}
	resources := "Slicing sul server"
	if update.RAM > 0 {
		resources = fmt.Sprintf("RAM %.2f GiB", float64(update.RAM)/(1<<30))
		if update.Limit > 0 {
			resources += fmt.Sprintf(" / %.1f GiB", float64(update.Limit)/(1<<30))
		}
	}
	if update.Cores != nil {
		resources += fmt.Sprintf("     |     CPU %.1f core", *update.Cores)
	}
	fmt.Printf("%d\t%s\t%s\n", update.Percent, stage, resources)
	return nil
}

func request(dir, input, output string, plate int) (string, error) {
	if plate < 1 || plate > 99 {
		return "", errors.New("numero piatto non valido")
	}
	if !strings.EqualFold(filepath.Ext(input), ".3mf") || strings.HasSuffix(strings.ToLower(input), ".gcode.3mf") {
		return "", errors.New("scegli il progetto .3mf da elaborare")
	}
	file, err := os.Open(input)
	if err != nil {
		return "", err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 || stat.Size() > 512<<20 {
		return "", errors.New("progetto vuoto o maggiore di 512 MiB")
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "client.crt"), filepath.Join(dir, "client.key"))
	if err != nil {
		return "", err
	}
	serverPEM, err := os.ReadFile(filepath.Join(dir, "server.crt"))
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(serverPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", errors.New("certificato server non valido")
	}
	server, err := x509.ParseCertificate(block.Bytes)
	if err != nil || len(server.IPAddresses) != 1 {
		return "", errors.New("server.crt deve contenere un solo indirizzo IP")
	}
	roots := x509.NewCertPool()
	roots.AddCert(server)
	endpoint := "https://" + net.JoinHostPort(server.IPAddresses[0].String(), "19443") + "/slice/"
	client := http.Client{
		Timeout:       40 * time.Minute,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{cert}}, TLSHandshakeTimeout: 10 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequest(http.MethodPost, endpoint+strconv.Itoa(plate), file)
	if err != nil {
		return "", err
	}
	req.ContentLength = stat.Size()
	req.Header.Set("Content-Type", "model/3mf")
	req.Header.Set("X-Orca-Progress", "1")
	trace := &httptrace.ClientTrace{Got1xxResponse: progress}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	fmt.Println("-1\tInvio del progetto\tConnessione protetta al server")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return "", fmt.Errorf("HTTP %d - %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if resp.Header.Get("Content-Type") != "model/3mf" || resp.ContentLength <= 0 || resp.ContentLength > 6<<30 {
		return "", errors.New("risposta inattesa dal server")
	}
	fmt.Printf("100\tDownload dell'anteprima\tRisultato %.2f MiB\n", float64(resp.ContentLength)/(1<<20))
	f, err := os.OpenFile(output, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if err != nil || n != resp.ContentLength || closeErr != nil {
		os.Remove(output)
		return "", errors.New("download incompleto, controlla spazio disponibile e connessione")
	}
	z, err := zip.OpenReader(output)
	if err != nil {
		os.Remove(output)
		return "", err
	}
	var paths int
	expected := fmt.Sprintf("Metadata/plate_%d.gcode", plate)
	for _, entry := range z.File {
		if entry.Name == expected && entry.UncompressedSize64 > 0 {
			paths++
		}
	}
	z.Close()
	if paths != 1 {
		os.Remove(output)
		return "", errors.New("anteprima G-code non valida")
	}
	var warning string
	if header := resp.Header.Get("X-Orca-Warning"); header != "" {
		if json.Unmarshal([]byte(header), &warning) != nil {
			warning = "Avviso di slicing non leggibile"
		}
	}
	return warning, nil
}

func chooseFile() (string, error) {
	const script = `[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$d=New-Object Windows.Forms.OpenFileDialog
$d.Filter="Progetto Snapmaker Orca (*.3mf)|*.3mf"
if ($d.ShowDialog() -eq 'OK') { [Console]::Write($d.FileName) }`
	path, err := exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", script).Output()
	return string(path), err
}

func run(plate int, output string, console *bufio.Reader) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(self)
	input := flag.Arg(0)
	standalone := output == ""
	if input == "" && standalone && runtime.GOOS == "windows" {
		input, err = chooseFile()
		if err != nil || input == "" {
			return err
		}
	}
	if input == "" || flag.NArg() > 1 {
		return errors.New("uso: orca-u1 [-plate 1] [-out anteprima.gcode.3mf] progetto.3mf")
	}
	if standalone {
		if plate == 0 {
			fmt.Print("Numero piatto (Invio per 1): ")
			line, _ := console.ReadString('\n')
			plate = 1
			if s := strings.TrimSpace(line); s != "" {
				plate, err = strconv.Atoi(s)
				if err != nil {
					return errors.New("inserisci un numero di piatto")
				}
			}
		}
		base := strings.TrimSuffix(input, filepath.Ext(input))
		output = fmt.Sprintf("%s-p%d-%s.gcode.3mf", base, plate, time.Now().Format("20060102-150405"))
	}
	// Machine-wide installations keep the client key in the user's profile.
	credentials := dir
	if runtime.GOOS == "windows" {
		if _, err := os.Stat(filepath.Join(dir, "client.key")); os.IsNotExist(err) {
			local, err := os.UserCacheDir()
			if err != nil {
				return err
			}
			credentials = filepath.Join(local, "Orca-U1")
		}
	}
	warning, err := request(credentials, input, output, plate)
	if err != nil {
		return err
	}
	if warning != "" {
		fmt.Fprintln(os.Stderr, warning)
		if standalone {
			fmt.Print("Invio per continuare...")
			console.ReadString('\n')
		}
	}
	fmt.Println(output)
	if !standalone || runtime.GOOS != "windows" {
		return nil
	}
	for _, folder := range []string{filepath.Dir(dir), filepath.Join(os.Getenv("ProgramFiles"), "Snapmaker_Orca")} {
		exe := filepath.Join(folder, "snapmaker-orca.exe")
		if _, err := os.Stat(exe); err == nil {
			return exec.Command(exe, output).Start()
		}
	}
	return errors.New("anteprima salvata. Apri il file .gcode.3mf con Snapmaker Orca")
}

func main() {
	plate := flag.Int("plate", 0, "numero del piatto, a partire da 1")
	out := flag.String("out", "", "percorso di un nuovo file di anteprima")
	flag.Parse()
	console := bufio.NewReader(os.Stdin)
	if err := run(*plate, *out, console); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if *out == "" && runtime.GOOS == "windows" {
			fmt.Print("Premi Invio per chiudere.")
			console.ReadString('\n')
		}
		os.Exit(1)
	}
}
