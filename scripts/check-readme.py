#!/usr/bin/env python3
"""Checks the commands and links of the README.

  scripts/check-readme.py               every download names the same version, and the
                                        commands that install Git and Go are the same in docs/build.md
  scripts/check-readme.py --run FOLDER  also does what the README tells users of this system to
                                        do, up to "connect", with the packages in FOLDER in
                                        place of the release

On a Mac with an Apple chip, --run also tries the half of the program for Intel, if Rosetta is there.
It hides Go (and Git on Windows), runs "status" and "help" instead of "connect", and does so again in a folder that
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
DOWNLOADS = ["tether-utility-VERSION.apk", "tether-utility-VERSION.apk", "tether-utility-mac.tar.gz", "tether-utility-windows.zip"]


def read(path):
    with open(os.path.join(ROOT, path), encoding="utf-8") as file:
        return file.read()


def blocks(text):
    return re.findall(r"^```\w+\n(.*?)^```$", text, re.M | re.S)


def only(pattern, text, what):
    """The groups of a pattern that has to be there once."""
    found = re.findall(pattern, text, re.M | re.S)
    if len(found) != 1:
        sys.exit(f"README.md has {what} {len(found)} times, not once")
    return found[0]


def closed_section(text, title):
    """What a click on the title shows. Only for one that has no other section inside."""
    return only(rf"<summary><b>{re.escape(title)}</b>[^<\n]*</summary>(.*?)</details>", text, f'the section "{title}"')


def block_to_connect(text, system):
    """The block below the line that starts with the system's name, as the README wants it on this computer."""
    part = only(r"^### 5\. Run this on the computer$(.*?)^### ", text, "step 5")
    block = only(rf"^\*\*{'Windows' if system == 'Windows' else 'Mac'}\*\*[^\n]*\n\n```\w+\n(.*?)^```$", part, f"the block for {system}")
    # What to write instead comes from the README too, so that this tries its words and not ours.
    if system == "Linux":
        linux, mac = only(r"^\*\*Mac\*\* \(Linux: write `([\w-]+)` instead of `([\w-]+)`, both times\)$", part, "what to write on Linux")
        if block.count(mac) != 2:
            sys.exit(f'"{mac}" is in the block {block.count(mac)} times, not both times')
    arm_linux, arm_mac, arm_windows, windows = only(
        r"^\| The computer has an ARM processor \| Linux: `([\w-]+)` instead of `([\w-]+)`\. Windows: `([\w-]+)` instead of `([\w-]+)`\.",
        text, "what to write on ARM")
    if system == "Linux":
        block = block.replace(arm_mac, arm_linux) if ARM else block.replace(mac, linux)
    if system == "Windows" and ARM:
        block = block.replace(windows, arm_windows)
    return block


def check_links():
    readme, build = read("README.md"), read("docs/build.md")
    problems = []
    links = re.findall(re.escape(RELEASE) + r'v([^/\s]+)/([^\s)"]+)', readme)
    versions = {version for version, _ in links}
    versions |= {v for _, name in links for v in re.findall(r"-(\d[\d.]*)\.apk$", name)}
    if len(versions) != 1:
        problems.append(f"the downloads in README.md must name one version, not {sorted(versions)}")
    names = sorted(name.replace(f"-{version}.apk", "-VERSION.apk") for version, name in links)
    if names != DOWNLOADS:
        problems.append(f"the downloads in README.md must be {DOWNLOADS}, not {names}")
    install = blocks(closed_section(readme, "Install Git and Go"))
    if len(install) != 3:
        problems.append(f"README.md installs Git and Go in {len(install)} blocks, not one each for Mac, Linux and Windows")
    for block in install:
        if block not in blocks(build):
            problems.append("docs/build.md does not have this block of README.md:\n" + block)
    if problems:
        sys.exit("\n".join(problems))
    print(f"README.md: {len(links)} downloads, all of version {versions.pop()}")


def tool(name):
    """A program that comes with Windows, whatever else is in this PATH."""
    return os.path.join(os.environ["SYSTEMROOT"], "System32", name)


def plain_windows():
    """What a PowerShell window has on a Windows where nothing was installed: no Go, no Git and
    none of Git's Unix tools, whose tar cannot open a zip."""
    windows = os.environ["SYSTEMROOT"]
    system = os.path.join(windows, "System32")
    env = dict(os.environ)
    env["PATH"] = os.pathsep.join([system, windows, os.path.join(system, "Wbem"),
                                   os.path.join(system, "WindowsPowerShell", "v1.0"), os.path.join(system, "OpenSSH")])
    env.pop("PSMODULEPATH", None)  # PowerShell 7 puts its own modules there, which 5.1 cannot load
    for name in ("go", "git"):
        found = shutil.which(name, path=env["PATH"])
        if found:
            sys.exit(f"{found} should not be there")
    for name in ("curl.exe", "tar.exe"):
        found = shutil.which(name, path=env["PATH"])
        if not found or os.path.normcase(found) != os.path.normcase(tool(name)):
            sys.exit(f"{name} is {found}, not the one of Windows")
        print(f"{name} is {found}")
    return env


def without_go():
    if SYSTEM == "Windows":
        return plain_windows()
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
        call = [tool("WindowsPowerShell\\v1.0\\powershell.exe"), "-NoProfile", "-Command", "\n".join(lines)]
    else:
        # With pipefail, because a download that fails into a pipe does not stop "-e" otherwise.
        call = [*prefix, "/bin/zsh" if SYSTEM == "Mac" else "bash", "-o", "pipefail", "-ec", commands]
    print(commands, flush=True)
    done = subprocess.run(call, cwd=folder, env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                          encoding="utf-8", errors="replace")
    print(done.stdout, flush=True)
    if done.returncode:
        sys.exit(f"it ended with {done.returncode}")
    return done.stdout


def has_mark(path):
    try:
        with open(path + ":Zone.Identifier", "rb"):
            return True
    except FileNotFoundError:
        return False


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
        marked = os.path.join(os.path.dirname(folder), "marked")
        with open(marked, "w", encoding="ascii"), open(marked + ":Zone.Identifier", "w", encoding="ascii") as mark:
            mark.write("[ZoneTransfer]\nZoneId=3\n")
        if not has_mark(marked):
            sys.exit("this check cannot see the mark of the web")
        for name in os.listdir(folder):
            if has_mark(os.path.join(folder, name)):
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
    lines = block_to_connect(read("README.md"), SYSTEM).splitlines(keepends=True)
    once, connect = "".join(lines[:-1]), lines[-1]
    if not connect.endswith(" connect\n") or " connect\n" in once or not lines[-2].startswith("cd "):
        sys.exit(f'the block for {SYSTEM} must end with "cd" and the one line that connects, which are for the next time too')

    class Handler(http.server.SimpleHTTPRequestHandler):
        def log_message(self, *args):
            pass

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Handler, directory=packages))
    threading.Thread(target=server.serve_forever, daemon=True).start()
    once, changed = re.subn(re.escape(RELEASE) + r"v[^/]+/", f"http://127.0.0.1:{server.server_port}/", once)
    if changed != 1:
        sys.exit("the block must download one file of the release")

    work = tempfile.mkdtemp(prefix="tether readme ")  # with a space
    folder = os.path.join(work, once.split()[-1])
    try:
        look = "".join(connect.replace(" connect", " " + word) for word in ("status", "help"))
        outputs = [shell(once + look, work, env, prefix)]
        check_download_mark(folder)
        if SYSTEM == "Windows":
            subprocess.run([tool("icacls.exe"), folder, "/deny", "*S-1-1-0:(WD,AD)"], check=True, stdout=subprocess.DEVNULL)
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
                subprocess.run([tool("icacls.exe"), folder, "/remove:d", "*S-1-1-0"], check=False, stdout=subprocess.DEVNULL)
            else:
                os.chmod(folder, stat.S_IRWXU)
        shutil.rmtree(work, ignore_errors=True)
    print(f"The README's commands for {SYSTEM} work, up to connect.")


for stream in (sys.stdout, sys.stderr):
    stream.reconfigure(errors="replace")  # Windows has no room for some letters in a pipe
if sys.argv[1:] and (len(sys.argv) != 3 or sys.argv[1] != "--run"):
    sys.exit(__doc__)
check_links()
if sys.argv[1:]:
    run_all(os.path.abspath(sys.argv[2]))
