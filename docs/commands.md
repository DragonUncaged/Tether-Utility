# Commands

Run these in the `desktop` folder. On Windows, write
`powershell -ExecutionPolicy Bypass -File .\tether.ps1` where these say `./tether.sh`,
and use PowerShell opened as administrator where they say `sudo`.

| | |
|---|---|
| `connect` | Connect until Ctrl-C. |
| `restore` | Put the network settings back after a crash, a kill or a restart. |
| `status` | Show whether you are connected and whether anything needs restoring. |
| `help` | Show all options. |
| `scan`, `probe`, `config`, `qr` | For troubleshooting. `help` explains them. |

`connect` and `restore` end with 0 when all is well, 1 when something failed, 2 for
wrong usage and 3 when network settings are still waiting to be restored.

## Giving the details another way

```sh
./tether.sh connect --mode local --host 192.168.43.1 --port 1080 --user tu-abcde  # asks for the password only
./tether.sh connect --mode local --qr            # paste the app's pairing text
./tether.sh connect --mode local --qr < file     # read it from a file or a pipe
```

Scripts can set `TETHER_PASSWORD` or `TETHER_QR`. A password on the command line is
not accepted, because other users of the computer can see it there. For the same
reason do not write `sudo TETHER_PASSWORD=...`; use
`sudo --preserve-env=TETHER_PASSWORD ./tether.sh connect ...`.
