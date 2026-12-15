"""One authenticated client sends a Snapmaker U1 project and gets one sliced plate."""
import json
import os
import re
import shutil
import ssl
import subprocess
import tempfile
import threading
import time
import zipfile
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

MIB = 1024 * 1024
SLOT = threading.Lock()
TLS = Path("/run/orca")
SLICER = "/app/bin/snapmaker-orca"


def check_project(path):
    with zipfile.ZipFile(path) as archive:
        entries = archive.infolist()
        if len(entries) > 20000 or sum(item.file_size for item in entries) > 4096 * MIB:
            raise ValueError("The uncompressed project is too large or contains too many files.")
        names = set()
        for item in entries:
            name = item.filename
            if (name.startswith("/") or "\\" in name or ":" in name or ".." in name.split("/")
                    or name in names or item.flag_bits & 1 or name.lower().endswith(".gcode")):
                raise ValueError("Send the original 3MF project without G-code or protected files.")
            names.add(name)
        if "3D/3dmodel.model" not in names or "Metadata/project_settings.config" not in names:
            raise ValueError("Save the complete project as a 3MF file in Snapmaker Orca.")
        entry = archive.getinfo("Metadata/project_settings.config")
        if entry.file_size > 8 * MIB:
            raise ValueError("The project settings exceed 8 MiB.")
        config = json.loads(archive.read(entry))
        if not isinstance(config, dict) or config.get("printer_model") != "Snapmaker U1":
            raise ValueError("Select the Snapmaker U1 printer and save the project.")
        if config.get("post_process"):
            raise ValueError("Disable post-processing scripts before slicing on the server.")


def run_slicer(directory, command, report):
    env = dict(os.environ, HOME=str(directory), TMPDIR=str(directory), XDG_RUNTIME_DIR=str(directory))
    progress = directory / "progress.jsonl"
    if report:
        # Orca opens --pipe in write-only mode and writes one JSON record per change.
        progress.touch()
        command.extend(["--pipe", str(progress)])
    with subprocess.Popen(command, env=env, cwd=directory, stdout=subprocess.DEVNULL,
                          stderr=subprocess.DEVNULL) as process:
        try:
            if not report:
                return process.wait(timeout=1800)
            deadline = time.monotonic() + 1800
            percent, stage = 0, "Loading files"
            with progress.open("rb") as stream:
                while True:
                    for line in stream:
                        try:
                            event = json.loads(line)
                        except (ValueError, UnicodeError):
                            continue  # Some CLI warnings exceed its 512-byte message buffer.
                        if "message" in event and "total_percent" in event:
                            percent, stage = event["total_percent"], event["message"]
                    report(percent, stage)
                    try:
                        return process.wait(timeout=0.75)
                    except subprocess.TimeoutExpired:
                        if time.monotonic() >= deadline:
                            raise
        finally:
            if process.poll() is None:
                process.kill()


def slice_plate(directory, plate, report=None):
    project = directory / "project.3mf"
    result = directory / "preview.gcode.3mf"
    try:
        check_project(project)
    except (zipfile.BadZipFile, json.JSONDecodeError, UnicodeError, NotImplementedError, RecursionError):
        raise ValueError("Invalid 3MF project.") from None
    command = [SLICER, "--slice", str(plate), "--min-save", "--export-3mf", result.name,
               "--outputdir", str(directory), str(project)]
    code = run_slicer(directory, command, report)
    if code == -9:
        raise ValueError("The system stopped Orca. Check the memory limit of the slicing container.")
    summary = directory / "result.json"
    if not summary.is_file():
        raise ValueError(f"Orca returned no result (exit code {code}).")
    info = json.loads(summary.read_bytes())
    if code or info["return_code"]:
        raise ValueError("Orca: " + str(info.get("error_string", "slicing failed"))[:400])
    if [p["id"] for p in info["sliced_plates"]] != [plate]:
        raise ValueError("Orca did not slice the requested plate.")
    with zipfile.ZipFile(result) as archive:
        paths = [i for i in archive.infolist() if i.filename.endswith(".gcode")]
        if len(paths) != 1 or not paths[0].file_size or "Metadata/slice_info.config" not in archive.namelist():
            raise ValueError("The preview is incomplete or missing valid G-code.")
    return result, info["sliced_plates"][0].get("warning_message", "")


class Handler(BaseHTTPRequestHandler):
    timeout = 60
    protocol_version = "HTTP/1.1"

    def progress(self, percent, stage):
        data = {"percent": percent, "stage": stage}
        # Container-wide cgroup v2 readings. Progress also works without cgroup v2.
        group = Path("/sys/fs/cgroup")
        try:
            data["ram"] = int((group / "memory.current").read_text())
            limit = (group / "memory.max").read_text().strip()
            if limit.isdigit():
                data["limit"] = int(limit)
            cpu = int((group / "cpu.stat").read_text().splitlines()[0].split()[1])
            now = time.monotonic()
            if self.last_cpu:
                start, previous = self.last_cpu
                data["cores"] = round((cpu - previous) / (now - start) / 1e6, 1)
            self.last_cpu = now, cpu
        except (OSError, ValueError, IndexError):
            pass
        self.send_response_only(102, "Processing")
        self.send_header("X-Orca-Progress", json.dumps(data, ensure_ascii=True))
        self.end_headers()

    def handle(self):
        try:
            self.connection.do_handshake()
            super().handle()
        except (ssl.SSLError, ConnectionError, TimeoutError):
            # Also covers TCP-only health probes and cancelled downloads.
            return

    def reply(self, status, message):
        data = message.encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "text/plain; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path == "/health":
            self.reply(200, "Snapmaker Orca 2.4.2 / U1")
        else:
            self.reply(404, "Unknown endpoint.")

    def do_POST(self):
        match = re.fullmatch(r"/slice/([1-9][0-9]?)", self.path)
        if not match:
            return self.reply(400, "Invalid plate number.")
        length = self.headers.get("Content-Length", "")
        if self.headers.get("Transfer-Encoding") or not re.fullmatch("[0-9]{1,10}", length):
            return self.reply(411, "A Content-Length header is required.")
        if not 0 < int(length) <= 512 * MIB:
            return self.reply(413, "The project is empty or exceeds 512 MiB.")
        if not SLOT.acquire(blocking=False):
            return self.reply(409, "The server is already slicing a project. Try again when it finishes.")
        try:
            with tempfile.TemporaryDirectory() as tmp:
                directory = Path(tmp)
                remaining = int(length)
                deadline = time.monotonic() + 300
                with (directory / "project.3mf").open("xb") as out:
                    while remaining:
                        if time.monotonic() > deadline:
                            return self.reply(408, "The upload timed out.")
                        block = self.rfile.read1(min(remaining, MIB))
                        if not block:
                            return self.reply(400, "The upload was interrupted.")
                        out.write(block)
                        remaining -= len(block)
                try:
                    self.last_cpu = None
                    report = self.progress if self.headers.get("X-Orca-Progress") == "1" else None
                    result, warning = slice_plate(directory, int(match[1]), report)
                except ConnectionError:
                    self.close_connection = True
                    return
                except ValueError as error:
                    return self.reply(422, str(error))
                except subprocess.TimeoutExpired:
                    return self.reply(504, "Slicing exceeded the 30-minute time limit.")
                except (OSError, zipfile.BadZipFile, KeyError, TypeError):
                    return self.reply(500, "The server could not generate a preview.")
                with result.open("rb") as data:
                    self.send_response(200)
                    self.send_header("Content-Type", "model/3mf")
                    self.send_header("Content-Length", str(result.stat().st_size))
                    if warning:
                        self.send_header("X-Orca-Warning", json.dumps(warning[:500]))
                    self.end_headers()
                    shutil.copyfileobj(data, self.wfile, length=MIB)
        finally:
            SLOT.release()


if __name__ == "__main__":
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.minimum_version = ssl.TLSVersion.TLSv1_2
    context.load_cert_chain(TLS / "server.crt", TLS / "server.key")
    context.load_verify_locations(TLS / "client.crt")
    context.verify_mode = ssl.CERT_REQUIRED
    with ThreadingHTTPServer(("0.0.0.0", 9443), Handler) as server:
        server.socket = context.wrap_socket(server.socket, server_side=True, do_handshake_on_connect=False)
        server.serve_forever()
