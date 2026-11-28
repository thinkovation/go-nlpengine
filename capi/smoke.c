/* Smoke test for the C API: run the telephone analyzer.
 * Usage: capi_smoke <working-folder containing analyzers/ and data/> */
#include <stdio.h>
#include <string.h>

#include "nlpengine_c.h"

int main(int argc, char **argv) {
    if (argc < 2) {
        fprintf(stderr, "usage: %s <working-folder>\n", argv[0]);
        return 2;
    }
    char *err = NULL;
    nlp_engine *e = nlp_engine_new(argv[1], 1, &err);
    if (!e) {
        fprintf(stderr, "new: %s\n", err ? err : "?");
        nlp_string_free(err);
        return 1;
    }

    const char *text = "Call me at (555) 123-4567 tomorrow.\n";
    char *out = NULL;
    size_t out_len = 0;
    int rc = nlp_engine_analyze(e, "telephone", text, strlen(text), &out,
                                &out_len, &err);
    if (rc != NLP_OK) {
        fprintf(stderr, "analyze(telephone): rc=%d %s\n", rc, err ? err : "");
        nlp_string_free(err);
        nlp_engine_free(e);
        return 1;
    }
    nlp_string_free(out);

    /* A missing analyzer must be reported, not crash. */
    rc = nlp_engine_analyze(e, "no-such-analyzer", text, strlen(text), &out,
                            &out_len, &err);
    nlp_string_free(err);
    nlp_engine_free(e);
    if (rc != NLP_ERR_ANALYZER_NOT_FOUND) {
        fprintf(stderr, "expected NLP_ERR_ANALYZER_NOT_FOUND, got %d\n", rc);
        return 1;
    }
    printf("ok\n");
    return 0;
}
