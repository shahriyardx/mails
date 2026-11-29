# Learning (POST /learnspam, /learnham) needs this password. It comes from
# RSPAMD_PASSWORD through `rspamd --var` in compose.yaml. The port is never
# published: only Mails, on the same compose network, reaches it.
password = "$CONTROLLER_PASSWORD";
enable_password = "$CONTROLLER_PASSWORD";
secure_ip = [];
