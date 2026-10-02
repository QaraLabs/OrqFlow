{
  description = "OrqFlow development environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    # Nixpkgs 26.11 removed Intel macOS; 26.05 retains its security support.
    nixpkgs-darwin.url = "github:NixOS/nixpkgs/nixpkgs-26.05-darwin";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      nixpkgs,
      nixpkgs-darwin,
      flake-utils,
      ...
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        packageSource = if system == "x86_64-darwin" then nixpkgs-darwin else nixpkgs;
        pkgs = import packageSource { inherit system; };
      in
      {
        devShells.default = pkgs.mkShell (
          {
            GOROOT = "${pkgs.go}/share/go";
            PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD = "1";
            packages = with pkgs; [
              cargo-audit
              ffmpeg
              docker
              go
              go-task
              jdk21_headless
              nodejs_24
              pnpm
              postgresql
              sqlc
              gofumpt
              gci
              golangci-lint
            ] ++ lib.optionals stdenv.hostPlatform.isLinux [ chromium ];
            shellHook = ''
              export GOBIN="$PWD/bin"
            '';
          }
          // pkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
            CHROMIUM_EXECUTABLE_PATH = "${pkgs.chromium}/bin/chromium";
          }
        );
      }
    );
}
