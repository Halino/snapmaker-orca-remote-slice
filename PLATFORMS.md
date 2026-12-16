# Snapmaker Orca 2.4.2 platforms

These are the six packages in the [official Snapmaker release](https://github.com/Snapmaker/OrcaSlicer/releases/tag/v2.4.2). All use the same [Linux x86-64 slicing service](README.md#1-set-up-the-linux-server). The table distinguishes the Orca user interface from the small transfer program, `orca-u1`.

| Original package | Changes to Orca | Transfer program and checks |
| --- | --- | --- |
| Windows x64 installer | [First installation](README.md#2-update-the-installed-windows-application) or [upgrade from Beta 2](README.md#upgrading-an-existing-installation) | Windows x64 |
| Windows x64 portable | Same files, next to the portable launcher | Stock launcher and DLL match the installer byte for byte. Keep certificates in the Windows user profile. |
| Ubuntu 24.04 AppImage x86-64 | Experimental source patch, rebuild the AppImage | Linux amd64, plate 2 transfer tested on x86-64 |
| Flatpak x86-64 | Experimental source patch, rebuild the Flatpak | Linux amd64, Flatpak environment untested |
| Flatpak ARM64 | Experimental source patch, rebuild the Flatpak | Linux arm64, plate 2 transfer tested under QEMU outside Flatpak |
| macOS Universal | Experimental source patch, rebuild the app | Both Intel and Apple Silicon slices checked with lipo. No native run or distribution signature. |

Only Windows uses a replacement DLL. The Linux and macOS instructions are for developers. The graphical builds on those platforms still need compilation and end-to-end testing. Keep your original installation and back up your settings before trying a modified build.

## Linux and macOS sources

Follow [the checkout instructions](BUILD.md#sources-for-the-windows-package) through the application of `menu.patch`. Then run these commands from the same directory. The second patch enables the menu and selects the client directory on Unix systems.

```sh
git -C src apply --check ../unix.patch
git -C src apply ../unix.patch
git -C src diff --check
```

In the patched `src` directory use the upstream build script matching your target. Use a native build host with that architecture and the prerequisites listed by Snapmaker.

| Target | Build commands from `src` |
| --- | --- |
| Ubuntu 24.04 x86-64 | `./build_linux.sh -u` to install dependencies, then `./build_linux.sh -dsi` |
| Flatpak x86-64 | `./build_flatpak.sh -i -a x86_64 --low-memory` |
| Flatpak ARM64 | `./build_flatpak.sh -i -a aarch64 --low-memory` |
| macOS with Xcode | `./build_release_macos.sh -a universal` |

The upstream Flatpak manifest uses the local checkout. Use a clean build directory and keep all credentials outside the checkout. On macOS sign the finished application and helper for distribution, then notarize the package before sharing it.

## Transfer program

Each [Linux or macOS archive](https://github.com/Halino/snapmaker-orca-remote-slice/releases/tag/v2.4.2-remote-beta.3) contains the matching `orca-u1` executable at the top level of the extracted `OrcaRemote` directory. You can skip the Go commands below when using this executable. The archives contain the patches needed to build the graphical application separately.

To build the helper yourself, run the matching commands in the repository root with Go installed. The source in `windows/client.go` is shared across platforms. On Linux use the native Go architecture of the target machine.

```sh
# Linux amd64 or arm64, native host
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o orca-u1 windows/client.go

# macOS Universal, on a Mac with Xcode command line tools
CGO_ENABLED=0 GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o orca-intel windows/client.go
CGO_ENABLED=0 GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o orca-arm windows/client.go
lipo -create orca-intel orca-arm -output orca-u1
lipo -archs orca-u1
```

Choose **one** client directory on the host. The server setup creates `client.crt`, `client.key` and `server.crt`. Transfer these three files securely to that directory. The program finds them alongside the executable.

| Build | Shell assignment |
| --- | --- |
| Linux AppImage | `dir="${XDG_CONFIG_HOME:-$HOME/.config}/Orca-U1"` |
| Flatpak, default profile | `dir="$HOME/.var/app/io.github.Snapmaker.Snapmaker_Orca/config/Orca-U1"` |
| macOS | `dir="$HOME/Library/Application Support/Orca-U1"` |

```sh
install -d -m 700 "$dir"
install -m 700 orca-u1 "$dir/orca-u1"
# After transferring the three credentials
chmod 600 "$dir/client.key" "$dir/client.crt" "$dir/server.crt"
"$dir/orca-u1" -plate 1 "/path/to/project.3mf"
```

Use an editable U1 project in a writable folder for this transfer check. It saves the sliced archive beside the project. Test the patched application separately using the [integration checks](BUILD.md#integration-checks). Check access to the helper and Documents inside the Flatpak sandbox. Remove the modified build and return to the original package to roll back.
