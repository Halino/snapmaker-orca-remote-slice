# Remote slicing for Snapmaker Orca 2.4.2

[Docker image](https://github.com/Halino/snapmaker-orca-remote-slice/pkgs/container/snapmaker-orca-remote-slice) · [Compose](server/docker-compose.yml) · [DLL for Beta 2 users](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.3/Snapmaker_Orca.dll) · [Download Windows x64](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.3/OrcaRemote-2.4.2-Windows-x64.zip) · [All downloads and checksums](https://github.com/Halino/snapmaker-orca-remote-slice/releases/tag/v2.4.2-remote-beta.3) · [Build from source](BUILD.md)

Open the [arrow next to Slice plate](docs/plates-menu.png). Choose **Slice on server** for the selected plate or **Slice all on server** for all eligible plates. The toolpaths open in **Preview** in the same window. Switch back to **Prepare** to keep editing. The main slicing button still runs locally.

**Unofficial beta for Snapmaker U1 and [Snapmaker Orca 2.4.2](https://github.com/Snapmaker/OrcaSlicer/releases/tag/v2.4.2) only.** Use a Linux x86-64 server with Docker Compose v2 on a trusted network. All messages added by this beta are in English. Orca keeps its existing language setting. No print starts automatically.

| Desktop | What you get | What has been checked |
| --- | --- | --- |
| Windows x64 installer or portable | Replacement DLL and helper | Original launcher under Wine 10, four-colour preview, editing and slicing again. Native Windows and physical printing are still unverified. |
| Linux x86-64 and ARM64 | [Source patches and helper](PLATFORMS.md) | Transfers on x86-64 and emulated ARM64. The graphical builds still need testing. |
| macOS Intel and Apple Silicon | [Source patches and Universal helper](PLATFORMS.md) | Both architectures are present. No native build of the graphical app or Mac runtime test yet. |

![Four-colour test plate with toolpaths, filament use and estimated print time in the original Orca window under Wine](docs/preview.png)

## Multi-plate preview in Beta 3

- Select **Slice all on server** to queue eligible plates. Orca skips empty or blocked plates, exports the project once and uploads that snapshot for each plate. The server handles one request at a time and removes its files after every response.
- The selected plate runs last when eligible. Orca builds the 3D view once at the end. Use the [plate thumbnails in Preview](docs/plates-preview.png) to inspect the other results and return to **Prepare** to edit the model.
- Local extraction and G-code reading run in the background. The dialog shows MiB or lines processed, percentage and elapsed time. Cancel during import to stop the queue. Failed jobs also stop the queue. Already downloaded files stay in Documents.
- During **Building 3D toolpaths**, Orca draws the result on the desktop. This step can still pause the UI. The patch respects **GPU-accelerated G-code preview** in Preferences. The desktop still needs enough memory for the imported plates.

The Windows build was tested under Wine with a four-colour project, two different plates, cancellation and another run after moving one object. Native Windows and physical printing still need testing.

## What runs where

| Component | Purpose |
| --- | --- |
| `Snapmaker_Orca.dll` | Adds both server commands, progress dialogs and in-place preview. Keep the original launcher. |
| `OrcaRemote/orca-u1.exe` | Authenticates with a client certificate, uploads the project and saves the sliced archive in Documents. |
| [Docker service](server/) | Runs Snapmaker's Linux 2.4.2 CLI on the CPU. Reads live progress from Orca and reports container RAM and CPU use where cgroup v2 is available. |

Each request includes the full project and slices one plate. Both ends use mutual TLS. The application stores each job in a temporary RAM filesystem and removes it when finished. Local output files remain in Documents. Use a trusted private network and protect client keys. Only send projects you trust.

## Upgrading an existing installation

**From Beta 2 on Windows**, save your work and close Orca. Back up the current DLL separately from the original DLL. Replace only [Snapmaker_Orca.dll](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.3/Snapmaker_Orca.dll) in the folder containing `snapmaker-orca.exe`. The usual location is `C:\Program Files\Snapmaker_Orca`. Keep your launcher, `OrcaRemote\orca-u1.exe`, certificates and server configuration.

**From an older beta**, back up both modified files and copy `Snapmaker_Orca.dll` and `OrcaRemote\orca-u1.exe` from the [Windows ZIP](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.3/OrcaRemote-2.4.2-Windows-x64.zip). Keep the original launcher and your certificates. For a first installation, follow the server and desktop steps below.

To switch an existing worker to the published image, back up your Compose file and keep your certificates. Set `ORCA_BIND_IP` in `.env` and preserve any custom CPU, memory, port or TLS mount settings. Compare the [Compose file](server/docker-compose.yml) with yours before replacing it. The default expects `./tls` next to the file. While the worker is idle, run `docker compose config -q`, `docker compose pull` and `docker compose up -d --wait`. A working Beta 2 server is already compatible.

## 1. Set up the Linux server

The public Linux amd64 image is `ghcr.io/halino/snapmaker-orca-remote-slice:2.4.2-1`. No registry account or local build is required. [Image source and verification](BUILD.md#linux-server-image).

Install Docker with Compose v2, curl and OpenSSL. Run the following in Bash as a user with Docker access and sudo for the group change. Enter the server's stable LAN IPv4 address when prompted. The server IP becomes part of the certificate and the client reads it from there.

```bash
(
set -eu
umask 022
mkdir orca-u1-server
cd orca-u1-server
base=https://raw.githubusercontent.com/Halino/snapmaker-orca-remote-slice/1cba064bf43eabdef5e3b1e4d94a8e5b82cb8308/server
curl -fsSLo docker-compose.yml "$base/docker-compose.yml"
curl -fsSLo generate-cert.sh "$base/generate-cert.sh"
umask 077
read -r -p "Server LAN IPv4 address: " ORCA_BIND_IP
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
docker compose pull
docker compose up -d --wait
docker compose ps
curl -fsS --noproxy '*' --cacert tls/server.crt --cert "$HOME/Orca-U1/client.crt" --key "$HOME/Orca-U1/client.key" "https://$ORCA_BIND_IP:19443/health"
)
```

The last command should return `Snapmaker Orca 2.4.2 / U1`. This first-time procedure expects new directories. It generates an independent key pair for each side. The container runs as UID/GID 10001. The server private key stays in `orca-u1-server/tls`. The client folder contains only `server.crt`, `client.crt` and `client.key`. Move it to the Windows user profile using a secure transfer, then remove the transfer copy or store it securely. For later Compose commands, enter `orca-u1-server`.

The default limits are 4 CPUs and 12 GiB of RAM, including temporary files. Adjust `ORCA_CPUS` and `ORCA_MEMORY` in `orca-u1-server/.env` for larger jobs, leaving headroom for the OS and other services. For example, on a sufficiently large host use `ORCA_CPUS=8` and `ORCA_MEMORY=32g`. Apply changes with `docker compose up -d --wait` while idle. Restrict TCP 19443 to the clients that need it. Keep the service off the public Internet.

The read-only service writes each job to a private directory on a 6 GiB temporary filesystem. It removes the input, G-code, result and progress file after transfer, on errors and when it detects a disconnected client. The only host mount is the read-only TLS directory. Docker rotates service logs using three 10 MiB files.

For Komodo, put the `orca-u1-server` directory on the target host, including the local `.env` and `tls/` created there. Use one stack with **Files on host**, `docker-compose.yml` and **Run build** disabled. No Komodo account or agent is needed for plain Docker Compose.

## 2. Update the installed Windows application

1. Download [OrcaRemote-2.4.2-Windows-x64.zip](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.3/OrcaRemote-2.4.2-Windows-x64.zip). In PowerShell, compare the result of `Get-FileHash .\OrcaRemote-2.4.2-Windows-x64.zip` with [SHA256SUMS.txt](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.3/SHA256SUMS.txt) and extract the ZIP. Both custom binaries are unsigned. The separate DLL asset is for an existing installation with the matching helper.
2. Transfer the entire personal `Orca-U1` directory created above to `%LOCALAPPDATA%\Orca-U1`. For example, in PowerShell, replace the username and server address in `scp -r user@SERVER_IP:Orca-U1 "$env:LOCALAPPDATA"`. Keep these files private and separate from Program Files.
3. Close all Orca windows. Open the directory containing `snapmaker-orca.exe`, normally `C:\Program Files\Snapmaker_Orca`. In PowerShell, verify the original DLL before installing for the first time.

```powershell
(Get-FileHash .\Snapmaker_Orca.dll -Algorithm SHA256).Hash
```

The stock DLL from the official 2.4.2 installer has SHA-256 `35181A58F49F765EAE126639A399F1961117F126F69FCA2A2897E20C23A38F57`. Stop if it does not match. Keep a backup named `Snapmaker_Orca.dll.original-2.4.2`. When upgrading this mod keep that original backup and save the previous modified DLL separately.

4. Copy the **contents** of the ZIP's `Snapmaker_Orca` folder next to the original launcher. Confirm the Windows administrator prompt for the copy if needed. The installed files should be arranged as follows.

```text
Snapmaker_Orca/
  snapmaker-orca.exe                 original launcher
  Snapmaker_Orca.dll                 replacement
  Snapmaker_Orca.dll.original-2.4.2  backup
  OrcaRemote/
    orca-u1.exe
```

## 3. Check the preview

Open a U1 project or add a cube to an empty plate. Click the arrow next to **Slice plate** and choose **Slice on server**. The [progress panel](docs/progress.png) shows the plate, input size, elapsed time, stage, percentage and server resource use. It can stay at the same percentage while a long step runs. CPU is expressed in equivalent cores. The percentage comes from Orca. It measures the server calculation, excluding the download and local rendering.

To test **Slice all on server**, use two distinct plates and switch between their thumbnails in Preview. Move an object on one plate and repeat the operation. Only that plate’s toolpaths should change.

Each result is also saved as `U1-p<plate>-<date>-<time>.gcode.3mf` in Documents. Check toolpaths and object positions, return to **Prepare**, change the model and slice again. Inspect actual tool and filament assignments before printing. Upstream 2.4.2 can write `1 1 1 1` in [filament_maps](https://github.com/Snapmaker/OrcaSlicer/blob/v2.4.2/src/libslic3r/Format/bbs_3mf.cpp#L7983-L7991) even for a four-tool G-code file.

## Troubleshooting and rollback

| Symptom | Check |
| --- | --- |
| Missing menu or helper | Verify the DLL version, the folder layout and that the original launcher was restarted. Use the full Windows ZIP if the helper is missing or predates Beta 2. |
| Connection or certificate failure | Check the IP, TCP 19443 and the three files in the personal directory. Check `docker compose logs --tail 20 slicer`. |
| HTTP 409 | Only one job runs at a time. Retry after it completes. |
| HTTP 413, 422 or 504 | Upload a complete unsliced U1 project up to 512 MiB, without post-processing scripts. Check the returned error and available container memory. Slicing has a 30-minute limit. |
| Preview could not be attached | Keep the current project open. The downloaded archive is still in Documents if transfer succeeded. Check the active plate and project state. |

Certificates last 730 days. Regenerate both pairs in fresh private directories before expiry or when changing the server IP. Exchange the public certificates and restart the service. After a client key leak replace the client pair and the server's trusted client certificate. The system accepts a single trusted client certificate.

To undo the modification, close Orca, move the modified DLL aside, restore the original DLL under its original name and remove the added helper. Restore the original before upgrading Orca. Stop the Linux service with `docker compose down` from the server directory if no longer needed.

## Source and license

Modified on 16 December 2026. This project is independent of Snapmaker. The patch and service are provided under [GNU AGPL v3](LICENSE.txt). See [BUILD.md](BUILD.md) for the corresponding source, pinned upstream revisions and build steps. The helper also includes the [Go runtime notice](windows/LICENSE-Go.txt).
