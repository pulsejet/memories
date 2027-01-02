<template>
  <Modal ref="modal" @close="cleanup" v-if="show">
    <template #title>
      {{ t('memories', 'Share Album') }}
    </template>

    <template v-if="showEditFields">
      <span class="field-title">
        {{ t('memories', 'Name of the album') }}
      </span>

      <NcTextField
        v-model="albumName"
        type="text"
        name="name"
        :required="true"
        autofocus="true"
        :placeholder="t('memories', 'Name of the album')"
        :error="Boolean(albumNameError)"
        :helper-text="albumNameError"
      />
    </template>

    <AlbumCollaborators
      v-if="album"
      ref="collaborators"
      :album-name="album.basename"
      :collaborators="album.collaborators"
      :allow-public-link="true"
      v-slot="{ collaborators }"
    >
      <NcButton
        :aria-label="t('memories', 'Save collaborators for this album.')"
        variant="primary"
        :disabled="loadingAddCollaborators || !albumName.trim() || Boolean(albumNameError)"
        @click="save(collaborators)"
      >
        <template #icon>
          <XLoadingIcon v-if="loadingAddCollaborators" />
        </template>
        {{ t('memories', 'Save') }}
      </NcButton>
    </AlbumCollaborators>

    <XLoadingIcon class="album-share fill-block" v-else />
  </Modal>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, nextTick } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { showError } from '@services/utils/dialog';
import { InvalidFilenameError, validateFilename } from '@nextcloud/files';

import NcButton from '@nextcloud/vue/components/NcButton';
import NcTextField from '@nextcloud/vue/components/NcTextField';

import Modal from './Modal.vue';
import AlbumCollaborators from './AlbumCollaborators.vue';
import XLoadingIcon from '@components/XLoadingIcon.vue';

import { useModal } from '@services/modal';
import { t } from '@services/l10n';
import { useRouteIs } from '@services/route-is';
import { isAbortError, useAbort } from '@services/utils/abort-vue';
import * as utils from '@services/utils/common';
import * as dav from '@services/dav';

defineOptions({
  name: 'AlbumShareModal',
});

const route = useRoute();
const router = useRouter();
const routeIs = useRouteIs();
const modal = useTemplateRef('modal');
const { show, close } = useModal(modal);
const collaborators = useTemplateRef<InstanceType<typeof AlbumCollaborators>>('collaborators');

const album = ref<dav.IDavAlbum | null>(null);
const albumName = ref(String());
const loadingAddCollaborators = ref(false);
const abort = useAbort();

const showEditFields = computed(() => album.value?.basename?.startsWith('.link-'));

/**
 * Validation error for the new album name, if any. The name becomes a
 * folder name on the server, so it must satisfy the server's filename
 * rules (e.g. forbidden_filename_characters), otherwise adding photos
 * to the album fails later.
 */
const albumNameError = computed(() => {
  const name = albumName.value;
  if (!name.trim() || !album.value || album.value.basename === name) {
    return '';
  }
  try {
    validateFilename(name);
    return '';
  } catch (e) {
    if (e instanceof InvalidFilenameError) {
      return t('memories', 'Invalid album name: "{segment}" is not allowed.', { segment: e.segment });
    }
    throw e;
  }
});

console.assert(!_m.modals.albumShare, 'AlbumShareModal created twice');
_m.modals.albumShare = open;

async function open(user: string, name: string, link?: boolean) {
  const signal = abort.renew();
  show.value = true;

  // Load album info
  try {
    loadingAddCollaborators.value = true;
    albumName.value = name;
    album.value = await dav.getAlbum(user, name, { signal });
    signal.throwIfAborted();
  } catch (e) {
    if (isAbortError(e)) return;
    showError(t('memories', 'Failed to load album info: {name}', { name }));
    show.value = false;
    return;
  } finally {
    if (!signal.aborted) loadingAddCollaborators.value = false;
  }

  // Check if we immediately want to share a link
  if (link) {
    await nextTick(); // load collaborators component
    collaborators.value?.createPublicLinkForAlbum();
  }
}

function cleanup() {
  abort.abort();
  show.value = false;
  album.value = null;
  albumName.value = String();
  loadingAddCollaborators.value = false;
}

async function save(collaboratorsIn: any[]) {
  if (!album.value) return;
  if (albumNameError.value) {
    showError(albumNameError.value);
    return;
  }
  const { basename } = album.value;
  const signal = abort.renew();
  try {
    loadingAddCollaborators.value = true;

    // Update album collaborators
    await dav.updateAlbum(album.value, { collaborators: collaboratorsIn }, { signal });
    signal.throwIfAborted();

    // Update album name if changed
    if (basename !== albumName.value) {
      album.value = await dav.renameAlbum(album.value, basename, albumName.value, { signal });
      signal.throwIfAborted();

      // Change route to new album name if we're on album page
      if (routeIs.Albums) {
        // Do not await but proceed to close modal instantly
        router.replace({
          name: route.name!,
          params: {
            user: route.params.user?.toString(),
            name: albumName.value,
          },
        });
      }
    }

    // Refresh timeline for metadata changes
    utils.bus.emit('memories:timeline:soft-refresh', null);

    // Close modal
    await close();
  } catch (error) {
    if (isAbortError(error)) return;
    console.error(error);
    showError(t('memories', 'Failed to update album.'));
  } finally {
    if (!signal.aborted) loadingAddCollaborators.value = false;
  }
}
</script>

<style lang="scss" scoped>
.album-share.loading-icon {
  height: 350px;
}

span.field-title {
  color: var(--color-text-maxcontrast);
}
</style>
