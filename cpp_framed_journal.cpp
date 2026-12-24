#include <array>
#include <cstdint>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <span>
#include <stdexcept>
#include <string>
#include <string_view>
#include <vector>

namespace journal {
constexpr std::array<std::uint8_t, 4> magic{'J', 'N', 'L', '1'};
constexpr std::uint32_t limit = 1024 * 1024;
constexpr std::size_t header_size = 12;
using Bytes = std::vector<std::uint8_t>;
enum class State { clean, partial, corrupt, io_error };
struct Result {
    State state;
    std::uintmax_t valid_bytes;
    std::uintmax_t records;
};
const char* name(State s) {
    switch (s) {
    case State::clean: return "clean";
    case State::partial: return "partial";
    case State::corrupt: return "corrupt";
    default: return "io_error";
    }
}
// Explicit little-endian format, independent of compiler struct padding.
void put32(Bytes& out, std::uint32_t n) {
    for (unsigned i = 0; i < 4; ++i)
        out.push_back(static_cast<std::uint8_t>(n >> (8 * i)));
}
std::uint32_t get32(std::span<const std::uint8_t> in) {
    std::uint32_t n = 0;
    for (unsigned i = 0; i < 4; ++i)
        n |= static_cast<std::uint32_t>(in[i]) << (8 * i);
    return n;
}
// IEEE CRC-32, for accidental corruption only; not authentication.
std::uint32_t crc32(std::span<const std::uint8_t> data) {
    std::uint32_t c = 0xffffffffu;
    for (auto b : data) {
        c ^= b;
        for (int bit = 0; bit < 8; ++bit)
            c = (c >> 1) ^ ((c & 1) ? 0xedb88320u : 0u);
    }
    return ~c;
}
Bytes encode(std::span<const std::uint8_t> payload) {
    if (payload.size() > limit) throw std::length_error("payload too large");
    auto n = static_cast<std::uint32_t>(payload.size());
    Bytes out(magic.begin(), magic.end());
    put32(out, n);
    put32(out, ~n);
    out.insert(out.end(), payload.begin(), payload.end());
    // Protect metadata and payload together.
    put32(out, crc32(out));
    return out;
}
std::size_t read(std::istream& in, std::span<std::uint8_t> dst) {
    if (dst.empty()) return 0;
    in.read(reinterpret_cast<char*>(dst.data()),
            static_cast<std::streamsize>(dst.size()));
    return static_cast<std::size_t>(in.gcount());
}
Result scan(std::istream& in) {
    Result r{State::clean, 0, 0};
    auto finish = [&r](State state) { r.state = state; return r; };
    while (true) {
        std::array<std::uint8_t, header_size> h{};
        auto got = read(in, h);
        if (in.bad() || (got < h.size() && !in.eof()))
            return finish(State::io_error);
        if (!got) return r;
        // A known-invalid prefix is corruption even if the header is short.
        for (std::size_t i = 0; i < got && i < magic.size(); ++i)
            if (h[i] != magic[i]) return finish(State::corrupt);
        if (got >= 8 && get32(std::span(h).subspan(4, 4)) > limit)
            return finish(State::corrupt);
        // Check whatever bytes of the inverse-length are available.
        for (std::size_t i = 8; i < got; ++i)
            if (h[i] != static_cast<std::uint8_t>(~h[i - 4]))
                return finish(State::corrupt);
        if (got < h.size()) return finish(State::partial);
        auto n = get32(std::span(h).subspan(4, 4));
        Bytes frame(h.begin(), h.end());
        frame.resize(header_size + n);
        auto body = std::span(frame).subspan(header_size);
        if (read(in, body) != n)
            return finish(in.bad() || !in.eof() ? State::io_error : State::partial);
        std::array<std::uint8_t, 4> trailer{};
        auto trailing = read(in, trailer);
        if (in.bad() || (trailing != trailer.size() && !in.eof()))
            return finish(State::io_error);
        auto expected = crc32(frame);
        for (std::size_t i = 0; i < trailing; ++i)
            if (trailer[i] != static_cast<std::uint8_t>(expected >> (8 * i)))
                return finish(State::corrupt);
        if (trailing != trailer.size()) return finish(State::partial);
        r.valid_bytes += header_size + n + trailer.size();
        ++r.records;
    }
}
Result scan_file(const std::filesystem::path& path) {
    if (!std::filesystem::is_regular_file(path)) return {State::io_error, 0, 0};
    std::ifstream in(path, std::ios::binary);
    if (!in) return {State::io_error, 0, 0};
    return scan(in);
}
} // namespace journal

int main(int argc, char** argv) {
    using namespace journal;
    try {
        if (argc < 3) throw std::runtime_error(
            "usage: journal inspect|repair FILE; journal append FILE MESSAGE");
        std::string_view cmd(argv[1]);
        std::filesystem::path path(argv[2]);
        if (cmd == "append" && argc == 4) {
            if (std::filesystem::exists(path) &&
                scan_file(path).state != State::clean)
                throw std::runtime_error("refusing append: inspect existing log first");
            std::string_view value(argv[3]);
            Bytes payload(value.begin(), value.end());
            auto data = encode(payload);
            std::ofstream out(path, std::ios::binary | std::ios::app);
            if (!out.write(reinterpret_cast<const char*>(data.data()),
                           static_cast<std::streamsize>(data.size())))
                throw std::runtime_error("write failed");
            out.close();
            if (!out) throw std::runtime_error("close failed");
            std::cout << "appended " << data.size() << " bytes\n";
            return 0;
        }
        if ((cmd == "inspect" || cmd == "repair") && argc == 3) {
            auto r = scan_file(path);
            std::cout << name(r.state) << " records=" << r.records
                      << " valid_bytes=" << r.valid_bytes << '\n';
            if (cmd == "repair" && r.state == State::partial) {
                std::filesystem::resize_file(path, r.valid_bytes);
                auto verified = scan_file(path);
                if (verified.state != State::clean ||
                    verified.valid_bytes != r.valid_bytes ||
                    verified.records != r.records)
                    throw std::runtime_error("repair readback failed");
                std::cout << "truncated incomplete tail; readback clean\n";
                return 0;
            }
            return r.state == State::clean ? 0 : r.state == State::partial ? 2 : 3;
        }
        throw std::runtime_error("invalid command or arguments");
    } catch (const std::exception& e) {
        std::cerr << e.what() << '\n';
        return 1;
    }
}

