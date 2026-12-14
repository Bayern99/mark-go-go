module github.com/Bayern99/mark-go-go

go 1.27.3

require (
	github.com/egoist/mygo v1.0.0-beta.12
	github.com/go-tex/math v0.50.0
	github.com/zkrebbekx/go-mermaid v0.1.6
	golang.org/x/image v0.46.0
	golang.org/x/text v0.43.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-opentype/opentype v0.13.0 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

tool (
	github.com/egoist/mygo/cmd/mygo
	github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
)

replace github.com/egoist/mygo => ./third_party/mygo

ignore (
	./build
	./docs/research
	./web/dist
	node_modules
)
