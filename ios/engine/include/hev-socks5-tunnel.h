// The functions of hev-socks5-tunnel that the app uses. They are declared in
// src/hev-main.h of its source, which build.sh downloads and compiles.
#ifndef TETHER_HEV_SOCKS5_TUNNEL_H
#define TETHER_HEV_SOCKS5_TUNNEL_H

// Runs until hev_socks5_tunnel_quit is called. Not 0 when it could not start.
int hev_socks5_tunnel_main_from_str(const unsigned char *config, unsigned int length, int tun_fd);
void hev_socks5_tunnel_quit(void);

#endif
