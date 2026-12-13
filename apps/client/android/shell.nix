# The tools android/build.sh needs, on NixOS. `--arg c-toxcore PATH` takes a local checkout.
{
  c-toxcore ? builtins.fetchGit {
    url = "https://github.com/iphydf/c-toxcore";
    ref = "refs/heads/api-0.3";
    submodules = true;
  },
}:
let
  android = import ((c-toxcore.outPath or c-toxcore) + "/other/android") { };
  inherit (android) pkgs;
  # SQLCipher's official library for each ABI. It comes without headers, so we
  # add the ones of SQLite.
  sqlcipher = pkgs.runCommand "sqlcipher-android" {
    nativeBuildInputs = [ pkgs.unzip ];
    src = pkgs.fetchurl {
      url = "https://repo1.maven.org/maven2/net/zetetic/sqlcipher-android/4.22.0/sqlcipher-android-4.22.0.aar";
      hash = "sha256-o+enuFNDb7ABFLJ+PmFySx/o3GegPNwk9iBH0jWDlhU=";
    };
  } ''
    unzip -q $src 'jni/*'
    mv jni $out
    cp -r ${pkgs.sqlite.dev}/include $out/
  '';
in
android.shell {
  platformVersions = [ "35" ];
  buildToolsVersions = [ "35.0.0" ];
  packages = with pkgs; [
    go pkg-config-unwrapped zip unzip curl
    # fonts/emoji.sh.
    (python3.withPackages (p: [ p.fonttools ]))
  ];
  env.GOWORK = "off";
  env.SQLCIPHER_ANDROID = sqlcipher;
}
