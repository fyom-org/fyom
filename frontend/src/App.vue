<template>
  <div class="app-shell">
    <RouterView />

    <ToastContainer />
    <ConfirmDialog />
  </div>
</template>

<script setup lang="ts">
import ToastContainer from '@/components/ToastContainer.vue';
import ConfirmDialog from '@/components/ConfirmDialog.vue';
</script>

<style scoped>
.app-shell {
  min-height: 100vh;
}
</style>
