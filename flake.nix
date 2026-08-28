{
  description = "OrqFlow development environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    { nixpkgs, flake-utils, ... }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = import nixpkgs { inherit system; };
      in
      {
        devShells.default = pkgs.mkShell {
          GOROOT = "${pkgs.go}/share/go";
          packages = with pkgs; [
            docker
            go
            go-task
            nodejs_24
            pnpm
            sqlc
            gofumpt
            gci
            golangci-lint
          ];
          shellHook = ''
            export GOBIN="$PWD/bin"
          '';
        };
      }
    );
}
