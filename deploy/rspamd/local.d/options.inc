# Hyperscan only makes regular expressions faster; one person's mail does
# not need it.
disable_hyperscan = true;

# Ask the private resolver in this container (unbound.conf), so DNS
# blocklists such as Spamhaus answer.
dns {
  nameserver = ["127.0.0.1:5353"];
}
