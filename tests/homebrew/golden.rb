class Munshiji < Formula
  desc "Local-first personal finance app"
  homepage "https://github.com/schadokar/munshiji"
  version "1.2.3"

  on_macos do
    on_arm do
      url "https://example.test/releases/download/v1.2.3/munshiji_v1.2.3_darwin_arm64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000001"
    end
    on_intel do
      url "https://example.test/releases/download/v1.2.3/munshiji_v1.2.3_darwin_amd64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000002"
    end
  end

  on_linux do
    on_arm do
      url "https://example.test/releases/download/v1.2.3/munshiji_v1.2.3_linux_arm64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000003"
    end
    on_intel do
      url "https://example.test/releases/download/v1.2.3/munshiji_v1.2.3_linux_amd64.tar.gz"
      sha256 "0000000000000000000000000000000000000000000000000000000000000004"
    end
  end

  def install
    bin.install "munshiji"
  end

  service do
    run [opt_bin/"munshiji", "serve"]
    environment_variables MUNSHIJI_NO_BROWSER: "1"
    keep_alive true
    log_path var/"log/munshiji.log"
    error_log_path var/"log/munshiji.log"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/munshiji version")
  end
end
