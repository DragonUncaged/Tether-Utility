package engine

// Version is the pinned sing-box release. To move to another one, change this
// and every hash below, then run the engine tests with TETHER_TEST_ENGINE set.
const Version = "1.14.12"

const releaseBase = "https://github.com/SagerNet/sing-box/releases/download/v" + Version + "/"

// release is one official archive and the program inside it. The archive hash is
// the digest GitHub publishes for the file. The binary hash was taken from that
// archive and lets every later start re-check the copy on disk.
type release struct {
	archive   string
	sha256    string
	binSHA256 string
}

var releases = map[string]release{
	"darwin/amd64": {
		"sing-box-" + Version + "-darwin-amd64.tar.gz",
		"e98badddfa0b9fb19dd877dcf2c880cdd8c45974372abd4ef14b747643e6610b",
		"512056e38ded7237a169611d27a7c547cb46fdef450064800af0e782da820260",
	},
	"darwin/arm64": {
		"sing-box-" + Version + "-darwin-arm64.tar.gz",
		"3adef96d98ba1801b4f6af092a43f98d72bfffd773ce5b8a1e1f3b6f055c5e82",
		"031dab3f8884f668a74c3117e94f5dc1af01130ee6034b1a3a358fbc39e06345",
	},
	"linux/amd64": {
		"sing-box-" + Version + "-linux-amd64.tar.gz",
		"46c37c49897680f296d2af2b142ddc02fce6f9db139ffbf51b61389f6c22be2a",
		"e65b2468a3da341e2e12f0497014d3ce8456d512483f512f4e629721e61ebe0c",
	},
	"linux/arm64": {
		"sing-box-" + Version + "-linux-arm64.tar.gz",
		"7dcf7445d816d8a0069255625a70836bb1ff5750c7422d8a13ce74c0a3a19ff6",
		"25f3bfbd90da712229163f835ad8e786cf530453e6ea63bbeba838fd1a0cd586",
	},
	"windows/amd64": {
		"sing-box-" + Version + "-windows-amd64.zip",
		"9ac21f14aa2b5e7c9f93109959403fcdbce16932af774e134c34f0ee0da89a47",
		"a6537f3611a5b3859569d4669cc25668d6989d90b2345782e8b94754a7fd168c",
	},
	"windows/arm64": {
		"sing-box-" + Version + "-windows-arm64.zip",
		"06d435793cb06700ce52d8bcc09afbe8107265fc7e7ff733d612bc20720273ee",
		"5de65d015b26d8bfb2f9d200f4753c25a4fbc264427533ed9eaeb14ca65ffda1",
	},
}
