# No fasttext language model: it holds about 60 MB for a better guess at
# the language, which spam scoring barely uses. Rspamd falls back to its
# trigram detector and logs "cannot load fasttext model" once at start.
fasttext_model = "";
