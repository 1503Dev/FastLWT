@echo off
mkdir dist
SET CGO_ENABLED=0

SET GOOS=windows
SET GOARCH=386
go build -ldflags="-s -w" -o ./dist/flwt_win32.exe ./cmd/app/main.go

SET GOARCH=amd64
go build -ldflags="-s -w" -o ./dist/flwt_win64.exe ./cmd/app/main.go

SET GOARCH=arm64
go build -ldflags="-s -w" -o ./dist/flwt_arm64.exe ./cmd/app/main.go

SET GOOS=linux
SET GOARCH=386
go build -ldflags="-s -w" -o ./dist/flwt_linux32 ./cmd/app/main.go

SET GOARCH=amd64
go build -ldflags="-s -w" -o ./dist/flwt_linux64 ./cmd/app/main.go

SET GOARCH=arm64
go build -ldflags="-s -w" -o ./dist/flwt_arm64 ./cmd/app/main.go

echo Build complete! Check the ./dist folder.