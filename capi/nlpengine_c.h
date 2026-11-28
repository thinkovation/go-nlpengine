/*
 * Pure C API over the NLP++ engine (NLP_ENGINE in nlp-engine/lite).
 *
 * This header contains no C++ types so it can be consumed by cgo (and any
 * other C FFI). All strings returned through out-parameters are allocated
 * with malloc and must be released with nlp_string_free().
 *
 * The underlying engine is NOT known to be thread-safe and writes scratch
 * files relative to the process working directory; callers must serialize
 * all calls (the Go package does this with a package-level mutex).
 */
#ifndef NLPENGINE_C_H
#define NLPENGINE_C_H

#include <stddef.h>

#ifdef _WIN32
#  ifdef NLPENGINE_C_BUILD
#    define NLPENGINE_C_API __declspec(dllexport)
#  else
#    define NLPENGINE_C_API __declspec(dllimport)
#  endif
#else
#  define NLPENGINE_C_API
#endif

#ifdef __cplusplus
extern "C" {
#endif

typedef struct nlp_engine nlp_engine; /* opaque handle */

/* Status codes returned by nlp_engine_analyze. */
enum {
    NLP_OK = 0,
    NLP_ERR_ARGS = 1,               /* NULL or invalid argument */
    NLP_ERR_ANALYZER_NOT_FOUND = 2, /* no <analyzer>/spec/analyzer.seq */
    NLP_ERR_EXCEPTION = 3,          /* C++ exception inside the engine */
    NLP_ERR_ENGINE = 4              /* engine reported a non-zero status */
};

/*
 * Create an engine rooted at working_folder, which must contain the
 * "analyzers" and "data" directories. Returns NULL on failure and, if err
 * is non-NULL, stores an error message in *err.
 */
NLPENGINE_C_API nlp_engine *nlp_engine_new(const char *working_folder,
                                           int silent, char **err);

/*
 * Run an analyzer over input[0..input_len).
 *
 * analyzer is either a name resolved under <working_folder>/analyzers, or an
 * absolute path to an analyzer directory.
 *
 * On success returns NLP_OK and stores the analyzer's stream output in
 * *output / *output_len (may be empty). Most analyzers write their real
 * results to files in <analyzer>/output instead.
 */
NLPENGINE_C_API int nlp_engine_analyze(nlp_engine *engine,
                                       const char *analyzer,
                                       const char *input, size_t input_len,
                                       char **output, size_t *output_len,
                                       char **err);

/* Destroy an engine. Safe to call with NULL. */
NLPENGINE_C_API void nlp_engine_free(nlp_engine *engine);

/* Free a string returned by this API. Safe to call with NULL. */
NLPENGINE_C_API void nlp_string_free(char *s);

#ifdef __cplusplus
}
#endif

#endif /* NLPENGINE_C_H */
