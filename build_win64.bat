@echo off
mkdir dist
SET CGO_ENABLED=0

SET GOOS=windows
SET GOARCH=amd64
go build -ldflags="-s -w" -o ./dist/flwt_win64.exe ./cmd/app/main.go

echo Build complete! Check the ./dist folder.