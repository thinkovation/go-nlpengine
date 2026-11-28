// extern "C" shim over NLP_ENGINE. Modeled on wrap_analyze() in the Python
// binding (py-package-nlpengine/bindings.cpp), with two additions:
//   * the analyzer directory is validated up front, because
//     NLP_ENGINE::analyze() ignores init()'s result and would otherwise
//     dereference a stale/NULL analyzer;
//   * C++ exceptions are caught so they never unwind into Go.
#define NLPENGINE_C_BUILD
#include "nlpengine_c.h"

#include <cstdlib>
#include <cstring>
#include <exception>
#include <filesystem>
#include <sstream>
#include <string>
#include <vector>

#include "lite/nlp_engine.h"

namespace fs = std::filesystem;

// The engine builds paths with _stprintf/strcpy into fixed _TCHAR[MAXPATH]
// buffers (MAXPATH = 2048), so keep inputs well below that.
static const size_t kMaxPathLen = 1024;

struct nlp_engine {
    NLP_ENGINE *engine;
    std::string working_folder;
};

static char *dup_string(const std::string &s) {
    char *p = static_cast<char *>(std::malloc(s.size() + 1));
    if (p) {
        std::memcpy(p, s.data(), s.size());
        p[s.size()] = '\0';
    }
    return p;
}

static void set_err(char **err, const std::string &msg) {
    if (err) *err = dup_string(msg);
}

// Mirror the engine's own lookup in NLP_ENGINE::init(): an existing path is
// used as-is, otherwise the name is resolved under <working>/analyzers.
static fs::path resolve_analyzer(const nlp_engine *h, const char *analyzer) {
    fs::path p(analyzer);
    std::error_code ec;
    if (fs::exists(p, ec)) return p;
    return fs::path(h->working_folder) / "analyzers" / p;
}

extern "C" {

nlp_engine *nlp_engine_new(const char *working_folder, int silent, char **err) {
    if (err) *err = nullptr;
    if (!working_folder) {
        set_err(err, "working_folder is NULL");
        return nullptr;
    }
    if (std::strlen(working_folder) > kMaxPathLen) {
        set_err(err, "working_folder path too long");
        return nullptr;
    }
    try {
        NLP_ENGINE *eng = new NLP_ENGINE(std::string(working_folder), silent != 0);
        return new nlp_engine{eng, std::string(working_folder)};
    } catch (const std::exception &e) {
        set_err(err, std::string("engine construction failed: ") + e.what());
    } catch (...) {
        set_err(err, "engine construction failed: unknown C++ exception");
    }
    return nullptr;
}

int nlp_engine_analyze(nlp_engine *h, const char *analyzer, const char *input,
                       size_t input_len, char **output, size_t *output_len,
                       char **err) {
    if (err) *err = nullptr;
    if (output) *output = nullptr;
    if (output_len) *output_len = 0;
    if (!h || !h->engine || !analyzer || (!input && input_len) || !output ||
        !output_len) {
        set_err(err, "invalid argument");
        return NLP_ERR_ARGS;
    }
    try {
        if (std::strlen(analyzer) > kMaxPathLen) {
            set_err(err, "analyzer path too long");
            return NLP_ERR_ARGS;
        }
        fs::path dir = resolve_analyzer(h, analyzer);
        if (dir.string().size() > kMaxPathLen) {
            set_err(err, "analyzer path too long");
            return NLP_ERR_ARGS;
        }
        std::error_code ec;
        if (!fs::is_regular_file(dir / "spec" / "analyzer.seq", ec)) {
            set_err(err, "analyzer not found: " + dir.string());
            return NLP_ERR_ANALYZER_NOT_FOUND;
        }

        // The engine takes a mutable _TCHAR* (char on all platforms).
        std::vector<char> name(analyzer, analyzer + std::strlen(analyzer) + 1);
        std::istringstream in(std::string(input ? input : "", input_len));
        std::ostringstream out;

        int rv = h->engine->analyze(name.data(), &in, &out);
        if (rv != 0) {
            set_err(err, "engine returned status " + std::to_string(rv));
            return NLP_ERR_ENGINE;
        }

        std::string s = out.str();
        *output = dup_string(s);
        if (!*output) {
            set_err(err, "out of memory");
            return NLP_ERR_EXCEPTION;
        }
        *output_len = s.size();
        return NLP_OK;
    } catch (const std::exception &e) {
        set_err(err, std::string("analysis failed: ") + e.what());
    } catch (...) {
        set_err(err, "analysis failed: unknown C++ exception");
    }
    return NLP_ERR_EXCEPTION;
}

void nlp_engine_free(nlp_engine *h) {
    if (!h) return;
    try {
        delete h->engine;
    } catch (...) {
        // Never let a destructor exception escape into the caller.
    }
    delete h;
}

void nlp_string_free(char *s) { std::free(s); }

}  // extern "C"
