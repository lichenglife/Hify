import { defineConfig, presetUno, presetAttributify } from 'unocss'

export default defineConfig({
  presets: [presetUno(), presetAttributify()],
  theme: {
    colors: {
      primary: 'var(--hf-color-primary)',
      'primary-hover': 'var(--hf-color-primary-hover)',
    },
  },
})
