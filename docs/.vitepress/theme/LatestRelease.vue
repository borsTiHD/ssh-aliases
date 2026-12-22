<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { loadLatestRelease, type LatestRelease } from './latestRelease.ts'

const release = ref<LatestRelease>()

onMounted(async () => {
  release.value = await loadLatestRelease()
})
</script>

<template>
  <p>
    Latest stable release:
    <a href="https://github.com/borsTiHD/ssh-aliases/releases/latest">
      <template v-if="release"><strong>{{ release.version }}</strong> ({{ release.published }})</template>
      <template v-else>see GitHub Releases</template>
    </a>
  </p>
</template>
