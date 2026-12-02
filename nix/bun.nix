{ pkgs }:

# Pin official Bun 1.4.5 until nixpkgs catches up from 1.3.x.
# Exposes both the nixpkgs-packaged `bun` binary (for NixOS / Darwin devShell
# and wrapped CLI) and the raw unpatched `x86_64-linux` baseline archive for
# building portable non-Nix OVH standalone executables.
let
  version = "1.4.5";

  sources = {
    x86_64-linux = {
      url = "https://github.com/oven-sh/bun/releases/download/bun-v${version}/bun-linux-x64-baseline.zip";
      hash = "sha256-3LI6GKHC//EtV7zvaW27tC62f94p9DgW7LWVRZokxGM=";
    };
    aarch64-linux = {
      url = "https://github.com/oven-sh/bun/releases/download/bun-v${version}/bun-linux-aarch64.zip";
      hash = "sha256-GGVqO/DqVkH1eWrkITt1JVV5pwoP3tLzN5M3hVaM34Q=";
    };
    aarch64-darwin = {
      url = "https://github.com/oven-sh/bun/releases/download/bun-v${version}/bun-darwin-aarch64.zip";
      hash = "sha256-tda8LhPK8U5XyJZh6J79Bz/xYWW0G/5DiCYWQQYJzRA=";
    };
  };

  system = pkgs.stdenv.hostPlatform.system;
  selected =
    sources.${system} or (throw "nix/bun.nix: unsupported system ${system} for Bun ${version}");

  bunPkg = pkgs.bun.overrideAttrs (_: {
    inherit version;
    src = pkgs.fetchurl {
      inherit (selected) url hash;
    };
  });

  unpatchedLinuxX64BaselineZip = pkgs.fetchurl {
    inherit (sources.x86_64-linux) url hash;
  };
in
{
  inherit version unpatchedLinuxX64BaselineZip;
  bun = bunPkg;
}
