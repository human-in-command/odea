FROM ubuntu:24.04
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends curl git ca-certificates >/dev/null && useradd -m -s /bin/bash agent
COPY vibe /usr/local/bin/vibe
COPY home.sh /tmp/home.sh
USER agent
WORKDIR /home/agent
ENV PATH=/home/agent/.odea/bin:/home/agent/.local/bin:/usr/local/bin:/usr/bin:/bin
RUN bash /tmp/home.sh
