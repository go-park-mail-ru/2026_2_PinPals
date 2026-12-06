#!/bin/bash
# Выполняется один раз при создании кластера: подключаем наш каталог настроек из основного postgresql.conf.
set -e
echo "include_dir = '/etc/postgresql/conf.d'" >> "$PGDATA/postgresql.conf"
