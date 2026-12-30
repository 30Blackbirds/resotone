<script setup lang="ts" generic="Line extends { key: string; n: number }">
// What a question is about, one line for each number, with the numbers under
// each other.
defineProps<{ lines: Line[] }>()
const { locale } = useT()
</script>

<template>
  <ul class="cl">
    <li v-for="line in lines" :key="line.key">
      <b class="cl__n">{{ line.n.toLocaleString(locale) }}</b>
      <span><slot :line="line" /></span>
    </li>
  </ul>
</template>

<style scoped>
.cl {
  display: grid;
  gap: 6px;
  max-height: 240px;
  margin: 0;
  padding: 0;
  overflow: auto;
  overflow-wrap: anywhere;
  list-style: none;
}
.cl li {
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr);
  gap: 10px;
  align-items: baseline;
}
.cl__n {
  font-size: 20px;
  text-align: right;
}
</style>
