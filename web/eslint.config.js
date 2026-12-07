import js from '@eslint/js'
import globals from 'globals'
import pluginVue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'
import noEmoji from './eslint-rules/no-emoji.js'

export default tseslint.config(
  { ignores: ['dist/**', 'node_modules/**', 'coverage/**'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...pluginVue.configs['flat/recommended'],
  {
    files: ['**/*.vue'],
    languageOptions: {
      parserOptions: {
        parser: tseslint.parser,
        extraFileExtensions: ['.vue'],
      },
    },
  },
  {
    languageOptions: {
      globals: {
        ...globals.browser,
      },
    },
  },
  {
    files: ['src/App.vue'],
    rules: {
      'vue/multi-word-component-names': 'off',
    },
  },
  {
    // Markdown previews render sanitized output, so the v-html warning that
    // guards against injecting unsanitized markup does not apply to them.
    files: ['src/components/MarkdownEditor.vue', 'src/components/MarkdownView.vue'],
    rules: {
      'vue/no-v-html': 'off',
    },
  },
  {
    plugins: {
      'docs-library-mcp': {
        rules: {
          'no-emoji': noEmoji,
        },
      },
    },
    rules: {
      'docs-library-mcp/no-emoji': 'error',
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_' },
      ],
      '@typescript-eslint/no-explicit-any': 'error',
    },
  },
)
