# Commands

Run these in the folder that you [downloaded and unpacked](../README.md#5-run-this-on-the-computer), or in the `desktop` folder
of the code. On Windows, write
`powershell -ExecutionPolicy Bypass -File .\tether.ps1` where these say `./tether.sh`.

| | |
|---|---|
| `connect` | Use the phone for everything on this computer, until Ctrl-C. |
| `restore` | Put the network settings back after a crash, a kill or a restart. |
| `status` | Show whether you are connected, whether the phone still answers and has room for this computer as far as it can tell, and whether anything needs restoring. |
| `help` | Show all options. |
| `scan`, `probe`, `config`, `qr` | For troubleshooting. `help` explains them. |

`connect` and `restore` change network settings, so they ask for admin rights:

- **Mac and Linux:** for the password you use to log in to the computer, through `sudo`. It does not show while you type.
- **Windows:** with its usual **Yes** or **No**. It calls the publisher unknown, because the program is not signed. After
  **Yes** the rest happens in a new window.

Wait for **Connected**, and leave the window open. Every app on the computer then uses the phone's internet.

`connect` and `restore` end with 0 when all is well, 1 when something failed, 2 for
wrong usage and 3 when network settings are still waiting to be restored.

Ctrl-C puts the settings back. Then tap **Stop sharing** on the phone and turn its hotspot off. If the internet does not
work after a crash or a restart, run `./tether.sh restore`.

Next time you do not download anything again. Open a new window and go back to the folder. If you did not change the folder
before the download, this takes you there, and with an ARM processor on Linux or Windows the name ends with `arm64`:

| | |
|---|---|
| Mac | `cd tether-utility-mac` |
| Linux | `cd tether-utility-linux-x64` |
| Windows | `cd tether-utility-windows` |

While you are connected, the command looks once a minute whether the phone is still there and has room for this
computer, and every few seconds while one of the two is not so. So it can take a minute until it says that the phone has
stopped answering or serves too many other devices.

## Giving the details yourself

`connect` finds the phone and asks for a username and password only if the phone wants
them. If the phone is not where it is on its own hotspot, it looks through the network and asks
you to compare the address with the one in the app under **Connection details**. You can also
give them. With the address, it does not look for the phone:

```sh
./tether.sh connect --host 192.168.43.1
```

With the username too, it asks for the password only:

```sh
./tether.sh connect --host 192.168.43.1 --user anna
```

Or paste the app's pairing text when it asks for it:

```sh
./tether.sh connect --qr
```

It can also read that text from a file or a pipe:

```sh
./tether.sh connect --qr < file
```

Scripts can set `TETHER_PASSWORD` or `TETHER_QR`. A password on the command line is
not accepted, because other users of the computer can see it there.

On Windows, piped text and these variables do not get past the admin prompt. Use them in a PowerShell that you opened
with **Run as administrator**. PowerShell has no `<`, so use a pipe there:

```powershell
Get-Content file | powershell -ExecutionPolicy Bypass -File .\tether.ps1 connect --qr
```

Windows PowerShell 5.1 changes accents and other special letters in a pipe. If the login
has any, use `$env:TETHER_QR = Get-Content -Raw -Encoding UTF8 file` and leave out `--qr`.

Do not pipe what `tether.ps1 connect` prints into another command. PowerShell may then
end it on Ctrl-C before the network settings are back.

## Without an admin password

On a computer where you cannot get admin rights, `./tether.sh connect --mode local` changes no settings. It opens a proxy
at `127.0.0.1:2080`, for HTTP and SOCKS5, and only the apps that you point at it use the phone. In Firefox, for example:
Settings → Network Settings → Manual proxy configuration, SOCKS Host, SOCKS v5, "Proxy DNS when using SOCKS v5".
`--local-port` picks another port.
