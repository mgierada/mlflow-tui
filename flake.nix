{
  description = "mlflow-tui";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
      in {
        devShells.default = pkgs.mkShell {
          packages = [
            pkgs.go_1_27
            pkgs.gitleaks
            pkgs.go-migrate
            pkgs.golangci-lint
            pkgs.goreleaser
            pkgs.govulncheck
          ];
        };
      });
}
