#!/bin/bash
set -e
chown -R 10000:10000 /var/log/docker
crond
rm -f /var/run/rsyslogd.pid
# rsyslogd drops privileges to UID/GID 10000 by itself via $PrivDropToUser in
# rsyslog.conf. Do not use sudo or su here: both depend on PAM, which can fail
# in rootless or user-namespace-nested environments (goharbor/harbor#23156).
exec /usr/sbin/rsyslogd -n
