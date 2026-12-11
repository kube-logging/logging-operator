FROM ruby:4.0.10-alpine3.23 AS base

ARG BUILD_DEPS=" \
      make gcc g++ libc-dev \
      wget bzip2 zlib-dev git linux-headers \
      automake autoconf libtool build-base \
      ruby-dev libc6-compat geoip-dev \
      snappy-dev gnupg bash openssl-dev \
      "

ENV FLUENTD_VERSION=1.20.1

RUN addgroup -S -g 101 fluent && adduser -S -G fluent -u 100 fluent \
 # for log storage (maybe shared with host)
 && mkdir -p /fluentd/log \
 # configuration/plugins path (default: copied from .)
 && mkdir -p /fluentd/etc /fluentd/plugins \
 && chown -R fluent /fluentd && chgrp -R fluent /fluentd \
 && mkdir -p /buffers && chown -R fluent /buffers \
 && apk add --no-cache \
        ca-certificates \
        tini libmaxminddb geoip \
        snappy libssl3 libcrypto3 jemalloc \
 && apk add --no-cache $BUILD_DEPS \
 # Remove fortify headers to fix PATH_MAX compilation errors in native gems
 && rm -rf /usr/include/fortify \
 && echo 'gem: --no-document' >> /etc/gemrc \
 && gem install fluentd -v ${FLUENTD_VERSION} \
 && gem install bigdecimal -v 3.3.1 \
 # Ruby 4.0 bundles bigdecimal 4.0.1, which conflicts with the ~> 3.1 that fluent-plugin-kafka requires
 && rm -rf /usr/local/lib/ruby/gems/4.0.0/gems/bigdecimal-4.0.1 \
 && rm -rf /usr/local/lib/ruby/gems/4.0.0/specifications/bigdecimal-4.0.1.gemspec \
 && gem install ostruct -v 0.6.3 \
 && gem install oj -v 3.17.3 \
 && fluent-gem install specific_install -v 0.3.8 \
 && fluent-gem install fluent-plugin-label-router -v 0.5.0 \
 # fluent-plugin-label-router 0.5.0 requires fluentd < 1.18, so its install adds fluentd 1.17.1
 && gem uninstall fluentd --force --all -v "!= ${FLUENTD_VERSION}" \
 && fluent-gem install snappy -v 0.0.15 \
 && find /usr/local/bundle/gems/ -newer /etc/gemrc -exec chown fluent:fluent {} \; \
 && apk --no-cache del $BUILD_DEPS \
 && rm -rf /usr/local/bundle/cache/* && find /usr/local/bundle -name '*.o' -delete

COPY fluent.conf /fluentd/etc/
COPY entrypoint.sh /bin/
COPY healthy.sh /bin/

ENV FLUENTD_CONF="fluent.conf"
ENV LD_PRELOAD="/usr/lib/libjemalloc.so.2"
ENV MALLOC_CONF="dirty_decay_ms:400,muzzy_decay_ms:0,narenas:2,background_thread:true,thp:never,abort_conf:true"
RUN grep -q libjemalloc /proc/self/maps
# The newest installed fluentd runs, so a second one from a plugin or a lock file changes the version without notice.
RUN gem list --exact fluentd | tee /dev/stderr | grep -qFx "fluentd (${FLUENTD_VERSION})"
EXPOSE 24224 5140

USER fluent

ENTRYPOINT ["tini",  "--", "/bin/entrypoint.sh"]
CMD ["fluentd"]

### Image with all the filters
FROM base AS filters

ADD ./filters/Gemfile /Gemfile.filters
ADD ./filters/Gemfile.lock /Gemfile.filters.lock

USER root

ENV BUNDLE_WITHOUT="output,test,development"

RUN apk add --no-cache $BUILD_DEPS \
 && touch /etc/gemrc \
 && fluent-gem install --file Gemfile.filters \
 && find /usr/local/bundle/gems/ -newer /etc/gemrc -exec chown fluent:fluent {} \; \
 && apk --no-cache del $BUILD_DEPS \
 && rm -rf /usr/local/bundle/cache/* && find /usr/local/bundle -name '*.o' -delete
RUN gem list --exact fluentd | tee /dev/stderr | grep -qFx "fluentd (${FLUENTD_VERSION})"

USER fluent

### Image with all the filters and outputs
FROM filters AS full

ADD ./outputs/Gemfile /Gemfile.outputs
ADD ./outputs/Gemfile.lock /Gemfile.outputs.lock

USER root

RUN apk add --no-cache libcurl $BUILD_DEPS \
 # Remove fortify headers to fix PATH_MAX compilation errors in native gems
 && rm -rf /usr/include/fortify \
 && touch /etc/gemrc \
 && fluent-gem specific_install -l https://github.com/kube-logging/fluent-plugin-syslog_rfc5424.git --ref 4ab9f7df3757b0e31e4bc209acab05a518efdce3 \
 && fluent-gem specific_install -l https://github.com/kube-logging/fluent-plugin-elasticsearch.git --ref f711c4322e37852a83caab0385ba4567031eb9ab \
 && fluent-gem install --file /Gemfile.outputs \
 && find /usr/local/bundle/gems/ -newer /etc/gemrc -exec chown fluent:fluent {} \; \
 && apk --no-cache del $BUILD_DEPS \
 && rm -rf /usr/local/bundle/cache/* && find /usr/local/bundle -name '*.o' -delete
RUN gem list --exact fluentd | tee /dev/stderr | grep -qFx "fluentd (${FLUENTD_VERSION})"

USER fluent
