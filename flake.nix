{
  description = "Development environment for arr4agents";

  inputs = {
    flake-utils.url = "github:numtide/flake-utils";
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs = {
    self,
    flake-utils,
    nixpkgs,
  }: flake-utils.lib.eachDefaultSystem (system: let
    pkgs = import nixpkgs { inherit system; };
  in {
    devShells.default = pkgs.mkShell {
      packages = with pkgs; [
        # Go
        go
        gopls
        gotools          # goimports, stringer, ...
        golangci-lint
        delve

        # Release: sign binaries and container images
        cosign
        goreleaser

        # Misc
        curl             # poke the *arr APIs and the MCP endpoint by hand
        jq
        docker-client    # build the image against the system's daemon
      ];

      # Keep Go's module cache and build cache inside the project so a
      # fresh clone or a CI runner does not pollute $HOME.
      shellHook = ''
        export GOPATH="$PWD/.go"
        export GOMODCACHE="$GOPATH/pkg/mod"
        export GOCACHE="$GOPATH/cache"
        # Writable module cache dirs, so worktrees (and .go/) can be deleted.
        export GOFLAGS="-modcacherw''${GOFLAGS:+ $GOFLAGS}"
        export PATH="$GOPATH/bin:$PATH"

        # Pure Go only: the binary stays static for minimal containers.
        export CGO_ENABLED=0

        # Load private env files (gitignored), e.g. *arr URLs and API keys.
        for f in .env .env.local; do
          if [ -f "$f" ]; then
            set -a
            . "$f"
            set +a
          fi
        done
      '';
    };

    formatter = pkgs.nixfmt-rfc-style;
  });
}
