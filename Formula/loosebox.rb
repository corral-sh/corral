# Homebrew formula for Loosebox.
#
# Canonical copy lives in the tap: https://github.com/loosebox/homebrew-tap
#     brew install loosebox/tap/loosebox
# (auto-taps and auto-trusts; the explicit route is brew tap loosebox/tap +
#  brew trust loosebox/tap first)
# Keep this file and the tap's Formula/loosebox.rb identical; bump `tag` on
# every release (the release checklist in CLAUDE.md covers it).
class Loosebox < Formula
  desc "Run AI coding agents inside isolated Lima VMs on macOS and Linux"
  homepage "https://github.com/loosebox/loosebox"
  url "https://github.com/loosebox/loosebox.git",
      using: :git,
      tag:   "v0.12.1"
  license "Apache-2.0"
  head "https://github.com/loosebox/loosebox.git", using: :git, branch: "main"

  depends_on "go" => :build
  depends_on "lima"

  on_macos do
    depends_on macos: :ventura
  end

  def install
    version_str = build.head? ? "HEAD-#{Utils.git_short_head}" : version.to_s
    mod = "github.com/loosebox/loosebox"
    ldflags = %W[
      -s -w
      -X #{mod}/internal/cli.Version=#{version_str}
      -X #{mod}/internal/cli.Commit=#{Utils.git_short_head}
      -X #{mod}/internal/cli.Date=#{time.iso8601}
    ]
    system "go", "build", *std_go_args(ldflags: ldflags, output: bin/"loosebox"), "./cmd/loosebox"
    generate_completions_from_executable(bin/"loosebox", "completion")
  end

  def caveats
    s = <<~EOS
      First steps:
        loosebox setup                 # defaults + prerequisite check
        cd ~/Code/<project> && loosebox claude
    EOS
    on_linux do
      s += <<~EOS

        Linux (experimental) also needs KVM and QEMU, which Homebrew does not set up:
          sudo apt install qemu-system-x86 qemu-utils ovmf   # arm64: qemu-system-arm qemu-efi-aarch64
          sudo dnf install qemu-kvm qemu-img edk2-ovmf       # Fedora
          sudo usermod -aG kvm $USER                         # then log in again
        `loosebox doctor` checks all of it.
      EOS
    end
    s
  end

  test do
    assert_match "loosebox", shell_output("#{bin}/loosebox version")
  end
end
