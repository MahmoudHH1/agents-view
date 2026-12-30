class AgentsView < Formula
  desc "Local, zero-config 3D architectural studio and 100-agent mission control for coding agents"
  homepage "https://github.com/MahmoudHH1/agents-view"
  url "https://github.com/MahmoudHH1/agents-view/archive/refs/tags/v2.0.0.tar.gz"
  license "MIT"

  depends_on "go" => :build

  def install
    ldflags = "-s -w -X main.version=#{version}"
    system "go", "build", *std_go_args(ldflags: ldflags), "./cmd/agents-view"
  end

  service do
    run [opt_bin/"agents-view", "--headless"]
    keep_alive true
    working_dir var
    log_path var/"log/agents-view.log"
    error_log_path var/"log/agents-view.log"
  end

  test do
    assert_match "agents-view", shell_output("#{bin}/agents-view --version")
  end
end
