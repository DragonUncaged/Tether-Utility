# Commands

Run these in the `desktop` folder. On Windows, write
`powershell -ExecutionPolicy Bypass -File .\tether.ps1` where these say `./tether.sh`,
and use PowerShell opened as administrator where they say `sudo`.

| | |
|---|---|
| `connect` | Connect until Ctrl-C. |
| `restore` | Put the network settings back after a crash, a kill or a restart. |
| `status` | Show whether you are connected, whether the phone still answers, and whether anything needs restoring. |
| `help` | Show all options. |
| `scan`, `probe`, `config`, `qr` | For troubleshooting. `help` explains them. |

`connect` and `restore` end with 0 when all is well, 1 when something failed, 2 for
wrong usage and 3 when network settings are still waiting to be restored.

## The whole computer

Leave out `--mode local`, and every program on the computer uses the phone. This changes network settings, so it needs
admin rights. On Windows, open PowerShell as administrator.

```sh
sudo ./tether.sh connect
```

Ctrl-C puts the settings back. If the internet does not work after a crash or a restart, run `sudo ./tether.sh restore`.

## Other apps than Chrome

`connect --mode local` opens a port that takes both HTTP and SOCKS5. In Firefox, open
Settings → Network Settings → Manual proxy configuration, fill in SOCKS Host, and choose
SOCKS v5 and "Proxy DNS when using SOCKS v5". To try the port in a terminal:

```sh
curl -x socks5h://127.0.0.1:2080 https://example.com/
```

If port 2080 is taken, pick another one with `--local-port`.

## Giving the details yourself

`connect` finds the phone and asks for a username and password only if the phone wants
them. On a shared Wi-Fi instead of the phone's hotspot, it asks you to compare the address
with the one in the app under **Connection details**. You can also give them:

```sh
./tether.sh connect --mode local --host 192.168.43.1              # do not look for the phone
./tether.sh connect --mode local --host 192.168.43.1 --user anna  # asks for the password only
./tether.sh connect --mode local --qr            # paste the app's pairing text
./tether.sh connect --mode local --qr < file     # read it from a file or a pipe
```

PowerShell has no `<`. Use a pipe there:

```powershell
Get-Content file | powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect --mode local --qr
```

Windows PowerShell 5.1 changes accents and other special letters in a pipe. If the login
has any, use `$env:TETHER_QR = Get-Content -Raw -Encoding UTF8 file` and leave out `--qr`.

Do not pipe what `tether.ps1 connect` prints into another command. PowerShell may then
end it on Ctrl-C before the network settings are back.

Scripts can set `TETHER_PASSWORD` or `TETHER_QR`. A password on the command line is
not accepted, because other users of the computer can see it there. For the same
reason do not write `sudo TETHER_PASSWORD=...`; use
`sudo --preserve-env=TETHER_PASSWORD ./tether.sh connect ...`.
