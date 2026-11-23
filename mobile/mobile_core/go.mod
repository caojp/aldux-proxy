module aldux-proxy/client/mobile_core

go 1.27.3

require (
	aldux-proxy v0.0.0
	gvisor.dev/gvisor v0.0.0-20260915211658-a6f909f08a72
)

require (
	github.com/andybalholm/brotli v1.0.6 // indirect
	github.com/google/btree v1.1.2 // indirect
	github.com/gorilla/websocket v1.5.1 // indirect
	github.com/klauspost/compress v1.18.0 // indirect
	github.com/refraction-networking/utls v1.8.2 // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/xtaci/smux v1.5.57 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/exp v0.0.0-20250711185948-6ae5c78190dc // indirect
	golang.org/x/mobile v0.0.0-20261117202452-47699113848a // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace aldux-proxy => ../..

tool golang.org/x/mobile/cmd/gobind
