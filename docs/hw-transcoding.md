---
description: Configuration for hardware acceleration for transcoding with VA-API, NVENC and Jetson MMAPI
---

# Hardware Transcoding

This document describes setting up transcoding in Memories, specifically using hardware acceleration. Hardware acceleration can significantly improve transcoding performance, especially for high resolution videos. Memories supports transcoding using **CPU**, **VA-API**, **NVENC** and **Jetson MMAPI**.

## Overview

Newer Intel processors come with a feature called QuickSync that can significantly boost transcoding performance (4-5x improvement over x264 is common). QuickSync can be used for hardware accelerated transcoding using the VA-API in ffmpeg.

Note: VA-API acceleration may also work with some AMD GPUs.

To configure VAAPI, you need to have `/dev/dri` available to the Nextcloud instance with the `www-data` in the group owning the drivers. You also need the correct drivers and a compatible version of ffmpeg installed (older versions may not work with modern hardware).

NVIDIA GPUs support hardware transcoding using NVENC.

!!! tip "Hardware acceleration is optional"

    Hardware acceleration is optional and not required for Memories to function. Transcoding itself is disabled by default (`memories.vod.disable`). If you enable transcoding without hardware acceleration, Memories will use the CPU.

!!! bug "Filing bugs related to transcoding"

    If you have issues with hardware transcoding, reach out for [help](./faq.md#getting-help). Make sure you include details about your setup such as how the transcoder is set up, the version of each component and **the logs from the transcoder**.

## External Transcoder

!!! success "Recommended Configuration"

    The easiest and recommended way to use hardware transcoding in a docker environment is to use an external transcoder.
    This setup utilizes a separate docker container that contains the hardware drivers and ffmpeg.
    If you cannot do this, other installation methods are also possible.

[go-vod](https://github.com/pulsejet/memories/tree/master/go-vod), the transcoder of Memories, comes with a pre-built Docker image based on `jellyfin/jellyfin` (providing `jellyfin-ffmpeg`). The docker image connects to your Nextcloud instance and pulls the go-vod binary on startup. To set up an external transcoder, follow these steps.

1. Use a `docker-compose.yml` that runs the go-vod container and mounts the Nextcloud data directories to it. You must specify `NEXTCLOUD_HOST` to match the name of your Nextcloud container.

    ```yaml
    services:
      server:
        image: nextcloud
        volumes:
          - ncdata:/var/www/html

      go-vod:
        image: radialapps/go-vod
        restart: always
        init: true
        depends_on:
          - server
        healthcheck:
          test: ["CMD-SHELL", "curl -f http://localhost:47788/health || exit 1"]
          interval: 30s
          timeout: 5s
          retries: 3
          start_period: 30s
        environment:
          - NEXTCLOUD_HOST=http://your-nextcloud-host.com
          - NEXTCLOUD_ALLOW_INSECURE=1 # (self-signed certs or no HTTPS)
          - NVIDIA_VISIBLE_DEVICES=all
          - CACHE_DIR=/cache
          - GO_VOD_BRIDGE_ENABLED=true # (options: https://memories.gallery/system-config/)
          - GO_VOD_BRIDGE_MAX_WORKERS=4
          - GO_VOD_BRIDGE_MIN_WORKERS=1
          - GO_VOD_BRIDGE_WORKER_TTL=30
          - GO_VOD_BRIDGE_IDLE_TIME=5
        links:
          - web:your-nextcloud-host.com # (reach Nextcloud container directly)
        devices:
          - /dev/dri:/dev/dri # VA-API (omit for NVENC)
        volumes:
          - go-vod-cache:/cache
        # runtime: nvidia # (NVENC)
    ```

    !!! info "Persistent keyframe cache (CACHE_DIR)"

        go-vod caches extracted video keyframes and timeline hover storyboards
        (thumbnail sprites + VTT) in `CACHE_DIR`, overriding `memories.vod.cachedir`.
        Without a persistent volume (e.g. the `go-vod-cache` volume above, declared under top-level
        `volumes:`), the cache is lost on every container restart and keyframes are re-extracted
        from scratch, which is very slow for large videos.

    !!! question "What to set in `NEXTCLOUD_HOST`?"
        The `NEXTCLOUD_HOST` environment variable must be set to the URL of your Nextcloud instance. If you are using a reverse proxy, you must set this to the URL of the reverse proxy. If you are using a self-signed certificate or http, you must also set `NEXTCLOUD_ALLOW_INSECURE=1`. This URL is used to download the transcoder binary and to connect to the Nextcloud instance. It is best to use a local address here if possible to allow high throughput video transfer

    !!! tip "Setup for NVENC"
        If you want to use NVENC instead of VA-API, uncomment the `runtime` line and remove the `devices` section above. You will need to install the [NVIDIA Container Toolkit](https://docs.nvidia.com/datacenter/cloud-native/container-toolkit/install-guide.html) on your host. You may also need to switch to the CUDA scaler in the Memories admin panel.

        If you are running on Windows WSL 2, you can choose to use Docker's native support by adding resources to the container using [`docker run`](https://docs.docker.com/desktop/gpu/) or in [`docker-compose`](https://docs.docker.com/compose/gpu-support/). Alternatively, you can choose to [install the NVIDIA Container Toolkit meta-version in WSL](https://docs.nvidia.com/cuda/wsl-user-guide/index.html#cuda-support-for-wsl-2), then use `runtime: nvidia` to enable GPU support inside the container.

1. You can now configure the go-vod connect address in the Memories admin panel to point to the external container. go-vod uses port `47788` by default, so in our example the **connection address** would be set to **`go-vod:47788`**.

1. Finally, turn on **enable external transcoder** in the admin panel. This will initiate a test of the transcoder and show the result.

Your external transcoder should now be functional. You can check the transcoding logs by running `docker compose logs -f go-vod`.

!!! tip "Multiple transcoders"

    You can run multiple go-vod instances on separate hosts for more concurrency. List them all in the *connection addresses* field in the admin panel. Each client is sticky-routed to one server.

!!! tip "Usage with Nextcloud AIO"

    If you are not using NVENC, you can use the **memories community container**. Relevant documentation can be found [here](https://github.com/nextcloud/all-in-one/tree/main/community-containers/memories), and general directions on using community containers [here](https://github.com/nextcloud/all-in-one/tree/main/community-containers). AIO v7.7.0 or higher is required.

    Otherwise, if you want to use NVENC with AIO, you will need to put the container into the `nextcloud-aio` network. Also the `datadir` of AIO needs to be mounted at the same place as in its Nextcloud container into the go-vod container. Usually this would be `nextcloud_aio_nextcloud_data:/mnt/ncdata:ro` or `$NEXTCLOUD_DATADIR:/mnt/ncdata:ro`.

!!! info "Usage without Docker Compose"

    You can run a similar setup without `docker-compose`. Make sure that the Nextcloud and go-vod containers are in the same network and that the Nextcloud data directories are mounted at the same locations in both containers.

### Running as non-root

Depending on your setup, you may need to run the external transcoder container as non-root (e.g. if your files aren't accessible from the root user). If you do need to run as non-root, you can add the following to the `docker-compose.yml` file to your `go-vod` service.

**In most cases, this is not required.**

```yaml
services:
  go-vod:
    # [use the same configuration as above]

    # Replace www-data with the user that you want to run the container as.
    # This user must have access to your Nextcloud files volume as set up above.
    user: www-data:www-data
    working_dir: /tmp

    # The following line is required if you are using VA-API acceleration.
    # The GID should match the group of the /dev/dri/renderD128 device
    # on the host machine. You can get it by running this on the host:
    #   stat -c "%g" /dev/dri/renderD128
    # Replace 109 with the GID you get from the above command
    group_add: [109]
```

!!! tip "GPU on a separate machine"

    If your Nextcloud host does not have a GPU, you can also run go-vod on a different machine entirely and mount the Nextcloud data over NFS. A community-maintained setup guide and deploy script for this configuration (NVIDIA GPU with NVENC, NFS mount, external transcoder) is available at [jimnoneill/nextcloud-memories-gpu](https://github.com/jimnoneill/nextcloud-memories-gpu).

### NVIDIA Jetson multimedia API

The Jetson backend uses FFmpeg's nvmpi codecs. The [community Jetson image and Compose example](https://github.com/danhansen/go-vod-jetson#run) bundle go-vod, FFmpeg and the multimedia libraries. Choose an image tag matching your Memories release. The example was tested on Xavier NX with rootless Podman, a custom Tegra kernel and JetPack 6.2.3 userspace.

1. Add the example service to your Nextcloud network. Set `NEXTCLOUD_DOMAIN` to the hostname go-vod can use to reach Nextcloud over HTTPS and grant the service access to the Jetson device nodes listed in the example.
2. In Memories administration, set the external transcoder connection address to `go-vod:47788` and enable the external transcoder.
3. Play a video and select a rendition smaller than the source. Check the go-vod logs for `-c:v h264_nvmpi` in the FFmpeg command to verify hardware encoding. A direct-copy stream skips encoding.

The community image sets `GO_VOD_JETSON_MMAPI=true` on the go-vod service. For a custom installation, set this variable yourself and build FFmpeg with the [matching nvmpi fork and FFmpeg patches](https://github.com/danhansen/go-vod-jetson). go-vod tests one frame of the source for each rendition, trying hardware decode and encode first, then software decode with hardware encode, hardware decode with software encode, and finally software for both. Software encoding requires FFmpeg with libx264. Successful choices are cached in the transcoder cache directory by source revision and video settings.

The probe requests P010 or P012 for 10- and 12-bit HEVC and VP9 input and checks the decoded depth. Unsupported profiles, such as 12-bit HEVC 4:4:4 on the tested Xavier NX setup, fall back to software decoding. See the [nvmpi fork](https://github.com/danhansen/jetson-nvmpi) for the decoder, JPEG and encoder fixes bundled by the image.

## Internal Transcoder

Memories ships with an internal transcoder binary that you can directly use. In this case, you must install the drivers and ffmpeg on the same host as Nextcloud, and Memories will automatically handle starting and communicating with go-vod. This is also the default setup when you enable transcoding without hardware acceleration.

The internal transcoder connects back to Nextcloud over HTTP. The URL it uses is configured with `memories.vod.nc_url` in `config.php` (default `http://localhost:80`, also settable in the admin panel).

!!! danger "Advanced usage only"

    In most cases, it is easier to use an external transcoder when you need hardware acceleration.
    The internal transcoder is only suitable for CPU transcoding or if you do not use Docker.

### Bare Metal

If you are running Nextcloud on bare metal, you can install the drivers and ffmpeg directly on the host. If you are running Nextcloud in a Virtual Machine or LXC container configuration, you will also need to pass through the hardware resource to the Nextcloud machine. Some helpful guides can be found for [Proxmox VM](https://pve.proxmox.com/wiki/PCI_Passthrough) / [LXC Container](https://gist.github.com/packerdl/a4887c30c38a0225204f451103d82ac5?permalink_comment_id=4471564). 

On the Nextcloud machine, you will need to install the required drivers

```bash
## Ubuntu
sudo apt-get update
sudo apt-get install -y intel-media-va-driver-non-free ffmpeg # install VA-API drivers


## Alpine
apk update
apk add --no-cache bash ffmpeg libva-utils libva-vdpau-driver libva-intel-driver intel-media-driver mesa-va-gallium
```

And make sure that the `www-data` user has access to the `/dev/dri` devices. You can do this by adding the `www-data` user to the appropriate groups. First see to which group `/dev/dri/renderD128` belongs to with `sudo ls -l /dev/dri/`.

```bash
$ sudo ls -l /dev/dri/
crw-rw---- 1 root video  226,   0 Mar 19 20:38 card0
crw-rw---- 1 root video  226,   1 Mar 19 20:38 card1
crw-rw-rw- 1 root render 226, 128 Mar 19 20:38 renderD128   
```

Here, the `renderD128` device belongs to the `render` group. You can add `www-data` to that group as follows.

```bash
sudo usermod -aG render www-data
# in other cases the group may also be `video`, for example
```

In some cases, along with adding `www-data` to the appropriate groups, you may also need to set the permissions of the device manually:

```bash
sudo chmod 666 /dev/dri/renderD128
```

!!! tip "Multiple GPUs"
    If your host has multiple GPUs (e.g. an Intel iGPU alongside a discrete NVIDIA card),
    the Intel card may show up as `/dev/dri/renderD129` instead of `renderD128`.
    Set the correct render node in the admin settings (**HW Acceleration** →
    **VA-API device path**) or `memories.vod.vaapi.device` in `config.php`.

You can run a test using a sample video file to check if VA-API is working correctly for the `www-data` user:

```bash
# It may be best to run the following test from within your
# Nextcloud data directory (e.g. /mnt/ncdata/<user>/files/)

# download sample or or use any other video file
wget https://github.com/pulsejet/memories-assets/raw/main/sample.mp4
chown www-data:www-data sample.mp4

# check if VA-API is working
sudo -u www-data \
  ffmpeg -hwaccel vaapi -hwaccel_device /dev/dri/renderD128 -hwaccel_output_format vaapi \
  -i 'sample.mp4' -vcodec h264_vaapi \
  output-www-data.mp4
```

!!! warning "Beware of old ffmpeg and driver versions"

    Some package repositories distribute old ffmpeg versions that do not support some modern hardware. (e.g., the VA-API driver installed by `apt` in the current debian image used by Nextcloud only supports up to 10th generation Intel Ice Lake CPUs). To ensure you have a compatible version, you may want to remove your existing ffmpeg version and build the drivers and ffmpeg from source.

### Unraid

On Unraid, you can follow [these steps](https://github.com/pulsejet/memories/issues/936) to set up hardware transcoding with an external transcoder.

1. Search for `go-vod` in community apps and click the link in the upper right to get results from DockerHub
1. Select the option from `radialapps` and do a test install to generate a template
1. Enable `Advanced View` in the upper right
1. Add the `:latest` tag to the repository to ensure you have the latest version of `go-vod`
1. Under `Extra parameters`, add `--runtime=nvidia` (if using NVENC)
1. Add missing variables/paths as needed (see the screenshot at [this report](https://github.com/pulsejet/memories/issues/936)).
1. Make sure all volumes are mounted at the same location as the Nextcloud container, and are read-only.

Once the container is running, configure the external transcoder in the Memories admin section of the Nextcloud interface.

### TrueNAS Scale

On TrueNAS Scale system, you can create a custom docker apps to setup an external transcoder. 

1. Navigate Apps > Discover Apps > Install via YAML
1. Paste the following docker compose file:
   ```yaml
    networks:
      nextcloud-net:
        external: true
        name: ix-nextcloud_default
    services:
      go-vod:
        devices:
          - /dev/dri:/dev/dri
        environment:
          - NEXTCLOUD_HOST=https://your.nextcloud.domain
          - NVIDIA_VISIBLE_DEVICES=all
          - CACHE_DIR=/cache
        group_add:
          - 107
        image: radialapps/go-vod
        init: true
        networks:
          - nextcloud-net
        restart: always
        volumes:
          - bind:
              create_host_path: false
              propagation: rprivate
            read_only: true
            source: /path/to/your/userdata
            target: /var/www/html/data
            type: bind
   ```
   Modify the YAML file as needed. i.e. read other sections for enabling NVENC.
1. On Nextcloud settings, navigate to Memories. Set the connection address to `go-vod:47788`.

### Docker

!!! danger "Use an external transcoder"

    If you need hardware transcoding and use Docker, it can be significantly easier to use an external transcoder. See [above](#external-transcoder) for instructions.
    The instructions below, as a result, are mostly historical and **not recommended** for normal usage.

If you use Docker and want to use the internal transcoder, you need to:

1. Pass the `/dev/dri` device to the Nextcloud container. In `docker-compose.yml`:
   ```yaml
   nc:
     build: .
     restart: always
     devices:
       - /dev/dri:/dev/dri
   ```
1. Make sure the right drivers are installed. This can be done using a custom Dockerfile as illustrated below.
   ```Dockerfile
   FROM nextcloud:stable-fpm

   RUN apt-get update && \
       apt-get install -y lsb-release && \
       echo "deb http://ftp.debian.org/debian $(lsb_release -cs) non-free" >> \
          /etc/apt/sources.list.d/intel-graphics.list && \
       apt-get update && \
       apt-get install -y intel-media-va-driver-non-free ffmpeg && \
       rm -rf /var/lib/apt/lists/*

   COPY start.sh /
   CMD /start.sh
   ```

1. The `start.sh` should add the user to the video group and start php-fpm.
   ```bash
   #!/bin/bash
   GID=`stat -c "%g" /dev/dri/renderD128`
   groupadd -g $GID render2 || true # sometimes this is needed
   GROUP=`getent group $GID | cut -d: -f1`
   usermod -aG $GROUP www-data

   php-fpm
   ```

If you're using the `linuxserver/nextcloud` image, based on Alpine, you can add the following to the `docker-compose.yml` file to install the VA-API drivers and use the internal transcoder directly.

```yaml
devices:
  - /dev/dri:/dev/dri
environment:
  - DOCKER_MODS=linuxserver/mods:universal-package-install
  - INSTALL_PACKAGES=libva|libva-intel-driver|intel-media-driver|mesa-va-gallium
```

## Troubleshooting

### Basic Steps

If you have trouble with transcoding, try the following steps:

1. Check the admin panel for any errors. It may be possible that Memories cannot connect to the transcoder or you have a go-vod version mismatch.

1. Check the JS console and the logs of the transcoder. See [below](#logging) for instructions.

1. The admin panel lists a few options that work around driver bugs. For instance, if your portrait videos are rotated on VA-API or your NVENC stream hangs, try enabling these workarounds.

1. If you are using the internal transcoder, make sure you are running a new enough version of ffmpeg (shown in the admin panel). Generally you would need at least ffmpeg v5.x for most modern hardware but many operating systems ship with v4.x. One troubleshooting step is to build ffmpeg and the hardware drivers from source.

1. It may be helpful to run a manual test of ffmpeg in the same environment as the transcoder. See [above](#bare-metal) for instructions. Note that the transcoder output / logs contain the full ffmpeg command used for each transcode.

### Logging

When running an **external transcoder**, the logs go to the container's stdout. You can view them using 

```bash
docker compose logs -f go-vod     # for docker-compose
docker logs -f <container-name>   # if not using docker-compose
```

When using the **internal transcoder**, the logs go to `<tempdir>/<instanceid>.log`, where `<tempdir>` is `memories.vod.tempdir` and `<instanceid>` is in `config.php`. You can view them as illustrated below.

```bash
tail -f /tmp/go-vod/<instance-id>.log # bare metal

docker exec -it <container-name> cat /tmp/go-vod/<instance-id>.log # Docker
```
