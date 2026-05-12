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
          packages = with pkgs; [
            cargo-component
            docker
            gnumake
            go
            go-task
            jq
            nodejs_24
            pnpm
            rustup
            tree-sitter
            wasm-tools
          ];

          shellHook = ''
            export ORQFLOW_DEV_SHELL=1
            export PATH="$HOME/.cargo/bin:$PATH"
          '';
        };
      }
    );
}
