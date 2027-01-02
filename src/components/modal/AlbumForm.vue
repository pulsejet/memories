<template>
  <form v-if="!showCollaboratorView" class="album-form" @submit.prevent>
    <div class="form-inputs">
      <NcTextField
        ref="nameInput"
        type="text"
        name="name"
        autofocus="true"
        v-model="albumName"
        :required="true"
        :label="t('memories', 'Album name')"
        :label-visible="true"
        :error="Boolean(albumNameError)"
        :helper-text="albumNameError"
      />
      <NcTextField
        name="location"
        type="text"
        v-model="albumLocation"
        :label="t('memories', 'Location')"
        :label-visible="true"
      />
    </div>
    <div class="form-buttons">
      <span class="left-buttons">
        <NcButton
          v-if="displayBackButton"
          :aria-label="t('memories', 'Go back to the previous view.')"
          variant="tertiary"
          @click="back"
        >
          {{ t('memories', 'Back') }}
        </NcButton>
      </span>
      <span class="right-buttons">
        <NcButton
          v-if="sharingEnabled && !editMode"
          :aria-label="t('memories', 'Go to the add collaborators view.')"
          variant="secondary"
          :disabled="albumName.trim() === '' || Boolean(albumNameError) || loading"
          @click="showCollaboratorView = true"
        >
          <template #icon>
            <AccountMultiplePlus />
          </template>
          {{ t('memories', 'Add collaborators') }}
        </NcButton>
        <NcButton
          :aria-label="saveText"
          variant="primary"
          :disabled="!albumName.trim() || Boolean(albumNameError) || loading"
          @click="submit()"
        >
          <template #icon>
            <XLoadingIcon v-if="loading" />
            <Send v-else />
          </template>
          {{ saveText }}
        </NcButton>
      </span>
    </div>
  </form>

  <AlbumCollaborators
    v-else
    :album-name="albumName"
    :allow-public-link="false"
    :collaborators="[]"
    v-slot="{ collaborators }"
  >
    <span class="left-buttons">
      <NcButton
        :aria-label="t('memories', 'Back to the new album form.')"
        variant="tertiary"
        @click="showCollaboratorView = false"
      >
        {{ t('memories', 'Back') }}
      </NcButton>
    </span>
    <span class="right-buttons">
      <NcButton
        :aria-label="saveText"
        variant="primary"
        :disabled="albumName.trim() === '' || Boolean(albumNameError) || loading"
        @click="submit(collaborators)"
      >
        <template #icon>
          <XLoadingIcon v-if="loading" />
          <Send v-else />
        </template>
        {{ saveText }}
      </NcButton>
    </span>
  </AlbumCollaborators>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, onMounted, nextTick } from 'vue';

import { showError } from '@services/utils/dialog';
import { InvalidFilenameError, validateFilename } from '@nextcloud/files';
import NcButton from '@nextcloud/vue/components/NcButton';
import NcTextField from '@nextcloud/vue/components/NcTextField';

import AlbumCollaborators from './AlbumCollaborators.vue';

import { DateTime } from 'luxon';
import { t } from '@services/l10n';
import { isAbortError, useAbort } from '@services/utils/abort-vue';
import * as utils from '@services/utils/common';
import * as dav from '@services/dav';

import Send from 'vue-material-design-icons/Send.vue';
import AccountMultiplePlus from 'vue-material-design-icons/AccountMultiplePlus.vue';
import XLoadingIcon from '@components/XLoadingIcon.vue';

defineOptions({
  name: 'AlbumForm',
});

const props = defineProps<{
  album?: dav.IDavAlbum | null;
  displayBackButton?: boolean;
}>();

const emit = defineEmits<{
  (e: 'done', data: { album: dav.IDavAlbum }): void;
  (e: 'back'): void;
}>();

const nameInput = useTemplateRef<VueHTMLComponent>('nameInput');

const showCollaboratorView = ref(false);
const albumName = ref('');
const albumLocation = ref('');
const loading = ref(false);
const abort = useAbort();

/** Whether sharing is enabled. */
const editMode = computed(() => Boolean(props.album));
const saveText = computed(() => (editMode.value ? t('memories', 'Save') : t('memories', 'Create album')));

/** Whether sharing is enabled. */
const sharingEnabled = computed(() => true); // todo

/**
 * Validation error for the album name, if any.
 * The name becomes a folder name on the server, so it must satisfy the
 * server's filename rules (e.g. forbidden_filename_characters), otherwise
 * adding photos to the album fails later. Only names that will be written
 * are checked: editing the location of an existing album whose name is
 * already invalid on this server must stay possible, as must renaming it
 * to a valid name.
 */
const albumNameError = computed(() => {
  const name = albumName.value;
  if (!name.trim() || props.album?.basename === name) {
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

onMounted(() => {
  if (props.album) {
    albumName.value = props.album.basename;
    albumLocation.value = props.album.location;
  }
  nextTick(() => {
    nameInput.value?.$el.getElementsByTagName('input')[0].focus();
  });
});

function submit(collaborators: any[] = []) {
  if (!albumName.value.trim() || loading.value) {
    return;
  }

  if (albumNameError.value) {
    showError(albumNameError.value);
    return;
  }

  if (editMode.value) {
    handleUpdateAlbum();
  } else {
    handleCreateAlbum(collaborators);
  }
}

async function handleCreateAlbum(collaborators: any[] = []) {
  const signal = abort.renew();
  try {
    loading.value = true;
    const album = {
      basename: albumName.value,
      filename: `/photos/${utils.uid}/albums/${albumName.value}`,
      nbItems: 0,
      location: albumLocation.value,
      lastPhoto: -1,
      date: DateTime.now().toFormat('MMMM yyyy'),
      collaborators,
    };
    await dav.createAlbum(album.basename, { signal });
    signal.throwIfAborted();

    if (albumLocation.value !== '' || collaborators.length !== 0) {
      await dav.updateAlbum(album, { location: albumLocation.value, collaborators }, { signal });
      signal.throwIfAborted();
    }

    emit('done', { album });
  } catch (error) {
    if (isAbortError(error)) return;
    console.error(error);
    showError(t('memories', 'Failed to create album.'));
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}

async function handleUpdateAlbum() {
  const signal = abort.renew();
  try {
    loading.value = true;
    let album = { ...props.album! };
    if (album.basename !== albumName.value) {
      album = await dav.renameAlbum(album, album.basename, albumName.value, { signal });
      signal.throwIfAborted();
    }
    if (album.location !== albumLocation.value) {
      await dav.updateAlbum(album, { location: albumLocation.value }, { signal });
      signal.throwIfAborted();
      album.location = albumLocation.value;
    }
    emit('done', { album });
  } catch (error) {
    if (isAbortError(error)) return;
    console.error(error);
    showError(t('memories', 'Failed to update album.'));
  } finally {
    if (!signal.aborted) loading.value = false;
  }
}

function back() {
  emit('back');
}
</script>
<style lang="scss" scoped>
.album-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 4px 2px 2px;

  .form-inputs {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .form-buttons {
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-top: 4px;

    .left-buttons,
    .right-buttons {
      display: flex;
      align-items: center;
      gap: 8px;
    }

    .left-buttons {
      flex-grow: 1;
    }

    .right-buttons {
      justify-content: flex-end;
      flex-wrap: wrap;
    }
  }
}

// Footer buttons when the collaborator view is shown
// (these spans are slotted into AlbumCollaborators' .actions__slot)
.left-buttons {
  display: flex;
  align-items: center;
  flex-grow: 1;
}

.right-buttons {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}
</style>
