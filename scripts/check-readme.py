#!/usr/bin/env python3
"""Checks the commands and links of the README.

  scripts/check-readme.py               every download names the same version, and the
                                        commands that install Git and Go are the same in docs/build.md
  scripts/check-readme.py --run FOLDER  also does what the README tells users of this system to
                                        do, up to "connect", with the packages in FOLDER in
                                        place of the release

On a Mac with an Apple chip, --run also tries the half of the program for Intel, if Rosetta is there.
It hides Go, runs "status" and "help" instead of "connect", and does so again in a folder that
cannot be written to. It works in a temporary folder and changes no setting.
"""
import functools
import http.server
import os
import platform
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import threading

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RELEASE = "https://github.com/DragonUncaged/Tether-Utility/releases/download/"
SYSTEM = {"Darwin": "Mac", "Linux": "Linux", "Windows": "Windows"}.get(platform.system())
ARM = platform.machine().lower() in ("arm64", "aarch64")


def read(path):
    with open(os.path.join(ROOT, path), encoding="utf-8") as file:
        return file.read()


def blocks(text):
    return re.findall(r"^```\w+\n(.*?)^```$", text, re.M | re.S)


def section(text, heading):
    """The text below a heading, up to the next one of the same or a higher level."""
    level = len(heading) - len(heading.lstrip("#"))
    found = re.search(rf"^{re.escape(heading)}$(.*?)(?=^#{{1,{level}}} |\Z)", text, re.M | re.S)
    if not found:
        sys.exit(f'README.md has no heading "{heading}"')
    return found[1]


def check_links():
    readme, build = read("README.md"), read("docs/build.md")
    problems = []
    links = re.findall(re.escape(RELEASE) + r"v([^/\s]+)/([^\s)]+)", readme)
    versions = {version for version, _ in links}
    versions |= {v for _, name in links for v in re.findall(r"-(\d[\d.]*)\.apk$", name)}
    if len(versions) != 1:
        problems.append(f"the downloads in README.md must name one version, not {sorted(versions)}")
    if len(links) != 4:
        problems.append(f"README.md has {len(links)} downloads, not 4")
    for block in blocks(section(readme, "### Install Git and Go")):
        if block not in build:
            problems.append("docs/build.md does not have this block of README.md:\n" + block)
    if problems:
        sys.exit("\n".join(problems))
    print(f"README.md: {len(links)} downloads, all of version {versions.pop()}")


def without_go():
    kept = []
    for folder in os.environ["PATH"].split(os.pathsep):
        if shutil.which("go", path=folder):
            if folder in ("/bin", "/usr/bin"):
                sys.exit(f"Go is in {folder}, which cannot be hidden. Remove it from there first.")
        else:
            kept.append(folder)
    env = dict(os.environ, PATH=os.pathsep.join(kept))
    if shutil.which("go", path=env["PATH"]):
        sys.exit("Go is still there")
    return env


def shell(commands, folder, env, prefix=()):
    if SYSTEM == "Windows":
        # PowerShell 5.1 goes on after a program that failed.
        lines = [f"{line}\nif (-not $?) {{ exit 1 }}" for line in commands.strip().splitlines()]
        call = ["powershell", "-NoProfile", "-Command", "\n".join(lines)]
    else:
        call = [*prefix, "/bin/zsh" if SYSTEM == "Mac" else "bash", "-ec", commands]
    print(commands, flush=True)
    done = subprocess.run(call, cwd=folder, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    print(done.stdout, flush=True)
    if done.returncode:
        sys.exit(f"it ended with {done.returncode}")
    return done.stdout


def check_download_mark(folder):
    """macOS and Windows ask about programs that carry the mark of a download."""
    if SYSTEM == "Mac":
        for name in [".", *os.listdir(folder)]:
            marks = subprocess.run(["xattr", os.path.join(folder, name)], capture_output=True, text=True, check=True).stdout
            if "com.apple.quarantine" in marks:
                sys.exit(f"{name} is in quarantine, so Gatekeeper would ask")
        print("No file is in quarantine. Gatekeeper on this Mac:", flush=True)
        subprocess.run(["spctl", "--status"], check=False)
    if SYSTEM == "Windows":
        for name in os.listdir(folder):
            if os.path.exists(os.path.join(folder, name) + ":Zone.Identifier"):
                sys.exit(f"{name} has the mark of the web, so SmartScreen would ask")
        print("No file has the mark of the web.")


def run_all(packages):
    run(packages)
    if SYSTEM != "Mac" or not ARM:
        return
    # Programs that this starts run as Intel ones too, if they have such a half.
    intel = ("/usr/bin/arch", "-x86_64")
    if subprocess.run([*intel, "/usr/bin/true"], stderr=subprocess.DEVNULL, check=False).returncode:
        print("NOT TRIED: the half of the program for Intel. This Mac has no Rosetta.")
        return
    translated = subprocess.run([*intel, "/bin/sh", "-c", "sysctl -n sysctl.proc_translated"], capture_output=True, text=True, check=True)
    if translated.stdout.strip() != "1":
        sys.exit("the check of the Intel half would not run as Intel")
    print("\nAgain, with the half of the program for Intel:")
    run(packages, intel)


def run(packages, prefix=()):
    if not SYSTEM:
        sys.exit("The README has no part for this system")
    env = without_go()
    parts = blocks(section(read("README.md"), "### " + SYSTEM))
    if len(parts) != 2 or not parts[1].rstrip().endswith(" connect") or parts[1].count("\n") != 1:
        sys.exit(f'"### {SYSTEM}" needs two blocks: the download, and one line that connects')
    once, connect = parts
    if ARM and SYSTEM == "Linux":
        once = once.replace("x64", "arm64")
    if ARM and SYSTEM == "Windows":
        once = once.replace("windows", "windows-arm64")

    class Handler(http.server.SimpleHTTPRequestHandler):
        def log_message(self, *args):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Handler, directory=packages))
    threading.Thread(target=server.serve_forever, daemon=True).start()
    once, changed = re.subn(re.escape(RELEASE) + r"v[^/]+/", f"http://127.0.0.1:{server.server_port}/", once)
    if changed != 1:
        sys.exit("the first block must download one file of the release")

    work = tempfile.mkdtemp(prefix="tether readme ")  # with a space
    folder = os.path.join(work, once.split()[-1])
    try:
        look = "".join(connect.replace(" connect", " " + word) for word in ("status", "help"))
        outputs = [shell(once + look, work, env, prefix)]
        check_download_mark(folder)
        if SYSTEM == "Windows":
            subprocess.run(["icacls", folder, "/deny", "*S-1-1-0:(WD,AD)"], check=True, stdout=subprocess.DEVNULL)
        else:
            os.chmod(folder, 0o555)
        try:
            open(os.path.join(folder, "probe"), "w").close()
            print("This user can write everywhere, so the next run shows nothing new.")
        except PermissionError:
            print("Again, in a folder that cannot be written to:")
        outputs.append(shell(look, folder, env, prefix))
        for output in outputs:
            for text in ("Not connected.", "Tether Utility: use your phone's internet"):
                if text not in output:
                    sys.exit(f'it did not say "{text}"')
    finally:
        if os.path.isdir(folder):
            if SYSTEM == "Windows":
                subprocess.run(["icacls", folder, "/remove:d", "*S-1-1-0"], check=False, stdout=subprocess.DEVNULL)
            else:
                os.chmod(folder, stat.S_IRWXU)
        shutil.rmtree(work, ignore_errors=True)
    print(f"The README's commands for {SYSTEM} work, up to connect.")


if sys.argv[1:] and (len(sys.argv) != 3 or sys.argv[1] != "--run"):
    sys.exit(__doc__)
check_links()
if sys.argv[1:]:
    run_all(os.path.abspath(sys.argv[2]))
