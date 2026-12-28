#include <algorithm>
#include <charconv>
#include <chrono>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <optional>
#include <string>
#include <thread>

class Daemon {
public:
    explicit Daemon(int pid) : pid_{pid} {}

    void wait_until_idle() const {
        using namespace std::chrono_literals;
        std::this_thread::sleep_for(5s);
        for (int quiet = 0; quiet < 3; quiet = transfers() == 0 ? quiet + 1 : 0) {
            std::this_thread::sleep_for(1s);
        }
    }

    [[nodiscard]] long transfers() const {
        const std::filesystem::directory_iterator processes{"/proc"};
        return std::ranges::count_if(processes, [this](const auto& entry) {
            return parent_of(entry.path()) == pid_;
        });
    }

private:
    static std::optional<int> parent_of(const std::filesystem::path& process) {
        std::ifstream status{process / "status"};
        for (std::string line; std::getline(status, line);) {
            if (line.starts_with("PPid:\t")) {
                int parent{};
                const auto* first = line.data() + 6;
                if (std::from_chars(first, line.data() + line.size(), parent).ec == std::errc{}) {
                    return parent;
                }
                return std::nullopt;
            }
        }
        return std::nullopt;
    }

    int pid_;
};

int main() {
    try {
        Daemon{1}.wait_until_idle();
    } catch (const std::filesystem::filesystem_error& error) {
        std::cerr << error.what() << '\n';
        return 1;
    }
}
