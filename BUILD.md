# Corresponding source and builds

This independent modification of Snapmaker Orca was prepared on 15 December 2026. The DLL changes the Windows slice menu, opens a progress dialog, and loads the returned toolpaths into the selected plate in the current project. The upstream launcher, resources and printing plugins remain installed separately.

## Sources for the Windows package

| Component | Source |
| --- | --- |
| Snapmaker Orca 2.4.2 | [Exact upstream tree](https://github.com/Snapmaker/OrcaSlicer/tree/e8f1aa06d6881c87083fcb79c674479dae22b6a7) · [Source archive](https://github.com/Snapmaker/OrcaSlicer/archive/e8f1aa06d6881c87083fcb79c674479dae22b6a7.zip) |
| Profiles submodule | [Snapmaker profiles at the pinned revision](https://github.com/Snapmaker/snapmaker-profiles/tree/655b5b7f1711d1aa64d5fd00e061ba76514b0e4c) |
| Modifications | [menu.patch](menu.patch) · [unix.patch](unix.patch) · [Build workflow](.github/workflows/build.yml) |
| Helper | [client.go](windows/client.go) · [Go 1.26.6](https://go.dev/dl/#go1.26.6) |
| Linux service | [Python handler](server/server.py) · [Dockerfile](server/Dockerfile) · [Compose](server/docker-compose.yml) · [TLS setup](server/generate-cert.sh) |

The Windows DLL in [this beta](https://github.com/Halino/snapmaker-orca-remote-slice/releases/tag/v2.4.2-remote-beta.2) was built by [run 49600403866](https://github.com/Halino/snapmaker-orca-remote-slice/actions/runs/49600403866) using [the Windows patch at the build commit](https://github.com/Halino/snapmaker-orca-remote-slice/blob/6a9437ca9b71e293510fa8f503f9f7f09f8caf8a/menu.patch). The patch is identical in the Beta 2 release. Compare the DLL and package hashes against [SHA256SUMS.txt](https://github.com/Halino/snapmaker-orca-remote-slice/releases/download/v2.4.2-remote-beta.2/SHA256SUMS.txt).

The new multi-plate menu and background G-code import were built by [run 49749893495](https://github.com/Halino/snapmaker-orca-remote-slice/actions/runs/49749893495) using [the test revision](https://github.com/Halino/snapmaker-orca-remote-slice/tree/5233a3ba8a7a4040de83b865a1dd3b4ea52f6184). These changes are in the source on `main`. The current public Windows download remains Beta 2.

To reproduce Beta 2, use the [source of the matching release](https://github.com/Halino/snapmaker-orca-remote-slice/archive/refs/tags/v2.4.2-remote-beta.2.zip) with the pinned Snapmaker sources above. For a complete checkout with LFS files and profiles, use Git LFS and the following commands from the repository root.

```sh
git lfs install
git -c core.autocrlf=false clone --no-checkout https://github.com/Snapmaker/OrcaSlicer.git src
git -C src -c core.autocrlf=false checkout --detach e8f1aa06d6881c87083fcb79c674479dae22b6a7
git -C src submodule update --init --recursive
git -C src lfs pull
git -C src apply --check ../menu.patch
git -C src apply ../menu.patch
git -C src diff --check
```

For Linux and macOS, continue with the [additional source patch and platform build commands](PLATFORMS.md#linux-and-macos-sources).

## Linux server image

The [2.4.2-1 image](https://github.com/Halino/snapmaker-orca-remote-slice/pkgs/container/snapmaker-orca-remote-slice) was built by [run 49752310746](https://github.com/Halino/snapmaker-orca-remote-slice/actions/runs/49752310746) from [this revision](https://github.com/Halino/snapmaker-orca-remote-slice/tree/1cba064bf43eabdef5e3b1e4d94a8e5b82cb8308/server). Its [Dockerfile](server/Dockerfile) verifies the SHA-256 of the upstream [Snapmaker Orca 2.4.2 Linux Flatpak](https://github.com/Snapmaker/OrcaSlicer/releases/tag/v2.4.2) before unpacking it. The upstream source and profiles are linked above. The server uses the original Linux CLI. The desktop patches only affect the client.

To pull this exact image and inspect its revision, run

```sh
image=ghcr.io/halino/snapmaker-orca-remote-slice@sha256:37a07f2a9c77f18035c426657518c4ff3d145d451026732426de0e9e814d957b
docker pull "$image"
docker image inspect "$image" --format '{{index .Config.Labels "org.opencontainers.image.revision"}}'
```

Set `ORCA_IMAGE` in the Compose `.env` file to this full digest reference to pin it. To build locally from the repository root, run `docker build --platform linux/amd64 -t orca-u1:local server` and set `ORCA_IMAGE=orca-u1:local`. Use the same Compose file and TLS setup in both cases.

The [manual workflow](.github/workflows/image.yml) builds on a Linux runner and checks the service over mutual TLS before pushing. Use a fresh image tag for each new build. Update the Compose default and installation links to match the tested image. Keep keys, projects and machine-specific settings outside the repository.

## Windows DLL

Use Visual Studio 2022 with the C++ desktop workload, Windows SDK 10.0.26100.0, Perl, Python 3 and CMake 3.28.6. In an x64 Developer Command Prompt use the same commands as the workflow.

```bat
cd src
cmd /c build_release_vs2022.bat deps
set "DEPS=%CD%\deps\build\OrcaSlicer_dep\usr\local"
cmake -S . -B build -G "Visual Studio 17 2022" -A x64 -DBBL_RELEASE_TO_PUBLIC=1 -DCMAKE_BUILD_TYPE=Release -DCMAKE_PREFIX_PATH="%DEPS%" -DOPENSSL_ROOT_DIR="%DEPS%" -DWIN10SDK_PATH="C:/Program Files (x86)/Windows Kits/10/Include/10.0.26100.0"
cmake --build build --config Release --target Snapmaker_Orca -- /m:2 /verbosity:minimal
```

The output is `src/build/src/Release/Snapmaker_Orca.dll` relative to the repository root. The build downloads external dependencies. Toolchain changes and upstream dependency revisions can affect binary hashes.

For GitHub Actions on your own fork, generate an [age](https://github.com/FiloSottile/age) key locally with `age-keygen -o build.agekey`. Supply only the public recipient from `age-keygen -y build.agekey` as the workflow input. Download the encrypted artifact within one day, unpack it and run `age -d -i build.agekey -o Snapmaker_Orca.dll orca-dll.age`. Keep the private key local. Compare the DLL's SHA-256 against the log of the same run.

## Helper and server

From the repository root on Linux or macOS with Go installed, run

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet windows/client.go
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o orca-u1.exe windows/client.go
```

The server uses Python's standard library and extracts the official Linux x86-64 2.4.2 Flatpak pinned by SHA-256 in the Dockerfile. Follow the [server setup](README.md#1-set-up-the-linux-server) before testing.

## Integration checks

1. Start the server and verify its health using the three personal certificate files from the client directory. Use `curl --noproxy '*' --cacert server.crt --cert client.crt --key client.key "https://$ORCA_BIND_IP:19443/health"` with the actual address in the variable.
2. On the Windows test installation select a non-empty plate and choose **Slice on server**. Confirm that the panel updates and the current project remains editable. Verify the file contains only the requested plate's G-code.
3. Change an object, run the operation again and compare the updated preview. Test a second plate and a multi-colour U1 project. Verify that local slicing still works.
4. Verify rejection of a project containing post-processing commands without executing those commands. Check that the model is preserved on failure. No physical print is needed for these checks.

## Attribution

Snapmaker Orca derives from OrcaSlicer by SoftFever, Bambu Studio by Bambu Lab, PrusaSlicer by Prusa Research and Slic3r by Alessandro Ranellucci and contributors. See the [upstream acknowledgements](https://github.com/Snapmaker/OrcaSlicer/blob/e8f1aa06d6881c87083fcb79c674479dae22b6a7/README.md#license), [AGPL v3 license](LICENSE.txt), [Go runtime notice](windows/LICENSE-Go.txt), and licenses of the individual upstream dependencies.
