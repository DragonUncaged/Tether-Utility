# Phone to phone: not built, not in the app

Two sketches for using a sharing phone from another Android phone. They are
outside `app/` on purpose: nothing compiles them, and the app neither declares a
VPN service nor asks for its permissions.

What is missing is the main part, an engine that turns the VPN's packets into
SOCKS5 connections, and the username and password that the proxy can ask for.
