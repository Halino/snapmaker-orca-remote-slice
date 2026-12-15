# Slicing remoto per Snapmaker U1

[Scarica la beta Windows](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.1/OrcaRemote-2.4.2-Windows-x64.zip) · [Tutti i pacchetti](https://github.com/Halino/snapmaker-orca-remote-slice/releases/tag/v2.4.2-remote-beta.1) · [English instructions](README.md) · [Sorgenti e compilazione](BUILD.md)

La voce **Slice on server** invia una copia del progetto a un server Linux e apre i percorsi nella scheda **Anteprima** della finestra corrente. Puoi tornare in **Prepara** e continuare a modificare il modello. Il pulsante di slicing locale resta disponibile.

**Beta indipendente per [Snapmaker Orca 2.4.2](https://github.com/Snapmaker/OrcaSlicer/releases/tag/v2.4.2) e U1.** La versione Windows x64 è stata provata sotto Wine 10 con il launcher originale, un progetto a quattro colori e una seconda elaborazione dopo lo spostamento di un oggetto. Restano da verificare Windows nativo e la stampa fisica. Il server richiede Linux x86-64 su rete privata, Docker Compose v2, Git, curl e OpenSSL. Il servizio usa la CPU.

Per Windows portable valgono gli stessi due file. Per Linux AppImage, Flatpak x86-64 e ARM64 e macOS Universal sono disponibili [le modifiche ai sorgenti e le istruzioni sperimentali](PLATFORMS.md). Su Linux e macOS occorre ancora compilare e provare l'interfaccia di Orca.

## Installare il servizio

Da Bash sul server, usa un account con accesso a Docker e con sudo per modificare il gruppo dei certificati. Inserisci l'IPv4 locale stabile quando richiesto. Il client lo ricava dal certificato. I comandi per la prima installazione prevedono due cartelle nuove.

```bash
(
set -eu
umask 022
git clone --branch v2.4.2-remote-beta.1 --depth 1 https://github.com/Halino/snapmaker-orca-remote-slice.git
cd snapmaker-orca-remote-slice/server
umask 077
read -r -p "IPv4 del server sulla LAN: " ORCA_BIND_IP
mkdir -m 700 tls "$HOME/Orca-U1"
script="$PWD/generate-cert.sh"
(cd tls && sh "$script" server "$ORCA_BIND_IP")
printf 'ORCA_BIND_IP=%s\n' "$ORCA_BIND_IP" > .env
(cd "$HOME/Orca-U1" && sh "$script" client)
cp tls/server.crt "$HOME/Orca-U1/"
cp "$HOME/Orca-U1/client.crt" tls/
sudo chgrp 10001 tls tls/server.key tls/server.crt tls/client.crt
chmod 750 tls
chmod 640 tls/server.key tls/server.crt tls/client.crt
docker compose config -q
docker compose up -d --build --wait
docker compose ps
curl -fsS --noproxy '*' --cacert tls/server.crt --cert "$HOME/Orca-U1/client.crt" --key "$HOME/Orca-U1/client.key" "https://$ORCA_BIND_IP:19443/health"
)
```

La risposta attesa è `Snapmaker Orca 2.4.2 / U1`. Per i comandi Compose successivi entra nella cartella `snapmaker-orca-remote-slice/server`.

Il container usa UID e GID 10001 e monta `tls/` in sola lettura. Consenti il traffico TCP 19443 solo dai PC autorizzati nella rete privata. Il servizio autentica entrambe le parti tramite certificati. La chiave privata del server resta in `tls/server.key`. Proteggi la cartella personale `Orca-U1` che contiene la chiave del client.

I limiti iniziali sono 4 CPU e 12 GiB di RAM, inclusi i file temporanei. Puoi impostare `ORCA_CPUS` e `ORCA_MEMORY` in `server/.env`. Per esempio `ORCA_CPUS=8` e `ORCA_MEMORY=32g` se la macchina ha risorse sufficienti. A servizio inattivo applica le modifiche con `docker compose up -d --wait`.

Con Komodo usa uno stack **Files on host** sulla cartella `server` con `docker-compose.yml`, `.env` e `tls/` sul server di destinazione. Abilita **Run build**. Il file `.dockerignore` esclude le credenziali dalla compilazione dell'immagine.

## Installare il client Windows

1. Scarica lo ZIP per Windows x64. In PowerShell confronta il risultato di `Get-FileHash .\OrcaRemote-2.4.2-Windows-x64.zip` con [SHA256SUMS.txt](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.1/SHA256SUMS.txt), poi estrai lo ZIP. I due file modificati sono privi di firma digitale.
2. Trasferisci la cartella personale `Orca-U1` sotto `%LOCALAPPDATA%`. In PowerShell puoi usare `scp -r utente@IP_SERVER:Orca-U1 "$env:LOCALAPPDATA"` sostituendo l'utente e l'IP. Verifica che la cartella contenga `client.crt`, `client.key` e `server.crt`. Rimuovi la copia di trasferimento o conservala in un luogo sicuro.
3. Chiudi Orca. Apri PowerShell nella cartella di `snapmaker-orca.exe`, normalmente `C:\Program Files\Snapmaker_Orca`. Alla prima installazione esegui `(Get-FileHash .\Snapmaker_Orca.dll -Algorithm SHA256).Hash`. Per l'installer originale 2.4.2 il risultato deve essere `35181A58F49F765EAE126639A399F1961117F126F69FCA2A2897E20C23A38F57`. Se differisce, verifica la versione.
4. Rinomina la DLL originale in `Snapmaker_Orca.dll.original-2.4.2`. Se stai aggiornando una patch precedente conserva anche questa copia originale.
5. Copia il **contenuto** della cartella `Snapmaker_Orca` dello ZIP nella cartella dell'applicazione. I nuovi file sono `Snapmaker_Orca.dll` e `OrcaRemote\orca-u1.exe`. Lascia invariato il launcher.

## Prova e ripristino

Aggiungi un cubo al piatto di un progetto U1. Apri il [menu a freccia](docs/menu.png) accanto al tasto di slicing e scegli **Slice on server**. Il server riceve l'intero 3MF, calcola solo il piatto attivo e rimuove i file temporanei al termine. Invia esclusivamente progetti di cui ti fidi.

![Anteprima di un piatto di prova con quattro colori nella stessa finestra di Orca sotto Wine](docs/preview.png)

Il riquadro mostra piatto, dimensione del progetto, tempo trascorso, fase, percentuale e, con cgroup v2, RAM e CPU. La percentuale arriva dal motore di slicing e può restare ferma a lungo. Il download e la visualizzazione avvengono dopo il calcolo. In **Documenti** rimane una copia `.gcode.3mf` per ogni esecuzione.

Controlla i percorsi e i colori nella scheda **Anteprima**. Torna in **Prepara**, sposta il cubo e ripeti il test. Prima di stampare verifica gli abbinamenti tra filamenti e utensili. Nell'archivio l'esportatore originale 2.4.2 può scrivere `1 1 1 1` nel campo `filament_maps` anche con quattro utensili.

Il servizio accetta un solo lavoro alla volta, fino a 512 MiB e 30 minuti di calcolo. In caso di errore usa `docker compose logs --tail 20 slicer`. Verifica il modello U1, disattiva gli script di post-processing e controlla la memoria disponibile. Se il trasferimento riesce ma la finestra non mostra il risultato, recupera il file in Documenti.

I certificati durano 730 giorni. Prima della scadenza, o quando cambia IP, rigenerali in cartelle nuove e riavvia il servizio dopo la sostituzione. Se la chiave client viene esposta sostituisci anche il certificato autorizzato sul server.

Per rimuovere la modifica chiudi Orca, ripristina la DLL originale e rimuovi il client aggiunto. Ripristina la DLL originale prima di aggiornare Orca. Per disattivare il servizio usa `docker compose down` dalla cartella del server.

Modifica del 15 dicembre 2026 distribuita con [licenza GNU AGPL v3](LICENSE.txt).
