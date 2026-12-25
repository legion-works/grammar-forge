// ffi.rs - Foreign Function Interface for Rust to C

// Importing the necessary types from the standard library
use std::ffi::{CStr, CString}; // For handling C-compatible strings
use std::os::raw::{c_char, c_int}; // This allows us to use C-compatible types
use std::ptr;
use std::sync::Arc;

// Import some basic things from Harper
use harper_core::{
    core_version,
    linting::{Lint as CoreLint, LintGroup, Suggestion},
    parsers::MarkdownOptions,
    spell::{Dictionary, FstDictionary, MergedDictionary, MutableDictionary},
    DictWordMetadata, Document,
};

pub struct Lint {
    lint: CoreLint,
    rule_key: Arc<str>,
}

/// Gets the version of the Harper Core library as a string.
/// Returns a newly allocated string that must be freed by the caller using free().
#[no_mangle]
pub extern "C" fn harper_get_version() -> *mut c_char {
    match CString::new(core_version()) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Creates a new document from plain English text.
/// Returns a pointer to the document, or null if there was an error.
/// The caller is responsible for freeing the document using harper_free_document.
#[no_mangle]
pub extern "C" fn harper_create_document(text: *const c_char) -> *mut Document {
    if text.is_null() {
        return ptr::null_mut();
    }

    // Convert C string to Rust string
    let c_str = unsafe { CStr::from_ptr(text) };
    let text_str = match c_str.to_str() {
        Ok(s) => s,
        Err(_) => return ptr::null_mut(),
    };

    // Create the document
    let doc = Document::new_plain_english_curated(text_str);

    // Box the document and leak it to get a raw pointer
    Box::into_raw(Box::new(doc))
}

/// Creates a new document by parsing the text as Markdown. Code spans, fenced
/// code blocks, math, and HTML are masked as unlintable so Harper does not flag
/// inside them (reinforcing the "don't lint code" invariant at the engine).
/// If ignore_link_title is non-zero, Markdown link titles are also ignored.
/// Returns a pointer to the document, or null on error. The caller frees it with
/// harper_free_document, exactly like harper_create_document.
#[no_mangle]
pub extern "C" fn harper_create_document_markdown(
    text: *const c_char,
    ignore_link_title: c_int,
) -> *mut Document {
    if text.is_null() {
        return ptr::null_mut();
    }

    let c_str = unsafe { CStr::from_ptr(text) };
    let text_str = match c_str.to_str() {
        Ok(s) => s,
        Err(_) => return ptr::null_mut(),
    };

    // MarkdownOptions is #[non_exhaustive], so it cannot be struct-literal'd from
    // outside harper-core; start from the default and set the one field.
    let mut options = MarkdownOptions::default();
    options.ignore_link_title = ignore_link_title != 0;

    let doc = Document::new_markdown_curated(text_str, options);
    Box::into_raw(Box::new(doc))
}

/// Frees a document created by harper_create_document.
#[no_mangle]
pub extern "C" fn harper_free_document(doc: *mut Document) {
    if !doc.is_null() {
        unsafe {
            // Convert the raw pointer back to a Box and let it drop
            let _ = Box::from_raw(doc);
        }
    }
}

/// Gets the full text content of the document.
/// Returns a newly allocated C string that must be freed by the caller using free().
/// Returns NULL if the document is NULL or if memory allocation fails.
#[no_mangle]
pub extern "C" fn harper_get_document_text(doc: *const Document) -> *mut c_char {
    if doc.is_null() {
        return ptr::null_mut();
    }

    let doc = unsafe { &*doc };
    let text = doc.get_full_string();

    match CString::new(text) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Gets the number of tokens in the document.
/// Returns -1 if the document is NULL.
#[no_mangle]
pub extern "C" fn harper_get_token_count(doc: *const Document) -> c_int {
    if doc.is_null() {
        return -1;
    }

    let doc = unsafe { &*doc };
    doc.get_tokens().len() as c_int
}

/// Gets the text of a specific token in the document.
/// Returns a newly allocated C string that must be freed by the caller using free().
/// Returns NULL if the document is NULL, the index is out of bounds, or if memory allocation fails.
#[no_mangle]
pub extern "C" fn harper_get_token_text(doc: *const Document, index: c_int) -> *mut c_char {
    if doc.is_null() || index < 0 {
        return ptr::null_mut();
    }

    let doc = unsafe { &*doc };
    let tokens = doc.get_tokens();

    if index as usize >= tokens.len() {
        return ptr::null_mut();
    }

    let token = &tokens[index as usize];
    let text = doc.get_span_content_str(&token.span);

    match CString::new(text) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Maps a stable FFI dialect code to harper-core's Dialect. The codes are
/// defined by THIS crate (NOT harper-core's bit-flag discriminants, which are
/// 1/2/4/8/16) so the C ABI stays stable regardless of harper-core internals:
/// 0=American, 1=British, 2=Canadian, 3=Australian, 4=Indian. Unknown -> American.
fn dialect_from_code(code: c_int) -> harper_core::Dialect {
    match code {
        1 => harper_core::Dialect::British,
        2 => harper_core::Dialect::Canadian,
        3 => harper_core::Dialect::Australian,
        4 => harper_core::Dialect::Indian,
        _ => harper_core::Dialect::American,
    }
}

/// Creates a new lint group with curated rules for the given dialect code
/// (0=American, 1=British, 2=Canadian, 3=Australian, 4=Indian; unknown ->
/// American). Returns a pointer to the lint group, or null on error. The caller
/// must free it with harper_free_lint_group.
#[no_mangle]
pub extern "C" fn harper_create_lint_group_with_dialect(dialect: c_int) -> *mut LintGroup {
    let dictionary = FstDictionary::curated();
    let lint_group = LintGroup::new_curated(Arc::new(dictionary), dialect_from_code(dialect));
    Box::into_raw(Box::new(lint_group))
}

/// Creates a new lint group with curated rules (American dialect — back-compat
/// wrapper over harper_create_lint_group_with_dialect(0)).
/// Returns a pointer to the lint group, or null if there was an error.
/// The caller is responsible for freeing the lint group using harper_free_lint_group.
#[no_mangle]
pub extern "C" fn harper_create_lint_group() -> *mut LintGroup {
    harper_create_lint_group_with_dialect(0)
}

/// Reads a newline-delimited user word list from a C path. Blank lines and
/// lines starting with '#' (comments) are ignored; surrounding whitespace is
/// trimmed. Returns an empty Vec when the path is NULL/empty, not valid UTF-8,
/// or the file cannot be read (so a missing user dictionary never fails the
/// caller — it just yields no extra words).
fn read_user_words(path: *const c_char) -> Vec<String> {
    if path.is_null() {
        return Vec::new();
    }
    let p = match unsafe { CStr::from_ptr(path) }.to_str() {
        Ok(s) if !s.is_empty() => s,
        _ => return Vec::new(),
    };
    std::fs::read_to_string(p)
        .map(|s| {
            s.lines()
                .map(str::trim)
                .filter(|l| !l.is_empty() && !l.starts_with('#'))
                .map(str::to_string)
                .collect()
        })
        .unwrap_or_default()
}

/// An opaque handle bundling the curated dictionary with an optional user
/// dictionary stacked on top, as a single `Arc<MergedDictionary>`. The SAME
/// dictionary must back both the LintGroup AND every Document parsed for it:
/// harper-core's SpellCheck only skips a word whose TOKEN metadata (assigned at
/// document-parse time) marks it known, so a user word is only suppressed when
/// the document is parsed with this dictionary too — stacking it on the lint
/// group alone is not enough. Build the group with
/// harper_create_lint_group_from_dict and documents with
/// harper_create_document_*_with_dict. Free with harper_free_merged_dict.
pub struct MergedDict(Arc<MergedDictionary>);

/// Builds a merged dictionary handle: the curated set with an optional user
/// dictionary (newline-delimited words; blank lines and '#' comments ignored)
/// stacked on top. A NULL/empty path, non-UTF-8 path, or unreadable file yields
/// curated-only (never fails). The curated dictionary is added FIRST so curated
/// metadata wins on conflicts; user words only ADD previously-unknown words.
/// Returns a handle the caller must free with harper_free_merged_dict.
#[no_mangle]
pub extern "C" fn harper_create_merged_dict(user_dict_path: *const c_char) -> *mut MergedDict {
    let mut merged = MergedDictionary::new();
    merged.add_dictionary(FstDictionary::curated() as Arc<dyn Dictionary>);

    let words = read_user_words(user_dict_path);
    if !words.is_empty() {
        let mut user = MutableDictionary::new();
        for w in &words {
            user.append_word_str(w, DictWordMetadata::default());
        }
        merged.add_dictionary(Arc::new(user) as Arc<dyn Dictionary>);
    }

    Box::into_raw(Box::new(MergedDict(Arc::new(merged))))
}

/// Frees a merged dictionary handle created by harper_create_merged_dict.
#[no_mangle]
pub extern "C" fn harper_free_merged_dict(dict: *mut MergedDict) {
    if !dict.is_null() {
        unsafe {
            let _ = Box::from_raw(dict);
        }
    }
}

/// Gets the words of the dictionary, one on each line, in no fixed order.
/// A word can occur more than one time if the user dictionary repeats a curated word.
/// Returns a newly allocated string that must be freed by the caller using free().
/// The list does not include a word that contains a NUL character.
/// Returns NULL if dict is NULL.
#[no_mangle]
pub extern "C" fn harper_get_dictionary_words(dict: *const MergedDict) -> *mut c_char {
    if dict.is_null() {
        return ptr::null_mut();
    }
    let dict = unsafe { &*dict };
    let mut words = String::new();
    for word in dict.0.words_iter() {
        // A C string ends at the first NUL character.
        if word.contains(&'\0') {
            continue;
        }
        words.extend(word);
        words.push('\n');
    }
    match CString::new(words) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Creates a curated lint group backed by the given merged dictionary handle for
/// the given dialect code (see dialect_from_code). Returns NULL if dict is NULL.
/// The caller must free the group with harper_free_lint_group (and the dict
/// separately with harper_free_merged_dict — the Arc is cloned, so order does
/// not matter).
#[no_mangle]
pub extern "C" fn harper_create_lint_group_from_dict(
    dict: *const MergedDict,
    dialect: c_int,
) -> *mut LintGroup {
    if dict.is_null() {
        return ptr::null_mut();
    }
    let dict = unsafe { &*dict };
    let lint_group = LintGroup::new_curated(dict.0.clone(), dialect_from_code(dialect));
    Box::into_raw(Box::new(lint_group))
}

/// Creates a plain-English document parsed with the given merged dictionary
/// handle (so user-dictionary words are recognised at tokenisation time).
/// Returns NULL if dict or text is NULL, or on invalid UTF-8. Free with
/// harper_free_document.
#[no_mangle]
pub extern "C" fn harper_create_document_with_dict(
    dict: *const MergedDict,
    text: *const c_char,
) -> *mut Document {
    if dict.is_null() || text.is_null() {
        return ptr::null_mut();
    }
    let text_str = match unsafe { CStr::from_ptr(text) }.to_str() {
        Ok(s) => s,
        Err(_) => return ptr::null_mut(),
    };
    let dict = unsafe { &*dict };
    let doc = Document::new_plain_english(text_str, dict.0.as_ref());
    Box::into_raw(Box::new(doc))
}

/// Creates a Markdown document parsed with the given merged dictionary handle
/// (code spans/blocks, math, and HTML are masked unlintable; user-dictionary
/// words are recognised at tokenisation time). If ignore_link_title is non-zero,
/// Markdown link titles are also ignored. Returns NULL if dict or text is NULL,
/// or on invalid UTF-8. Free with harper_free_document.
#[no_mangle]
pub extern "C" fn harper_create_document_markdown_with_dict(
    dict: *const MergedDict,
    text: *const c_char,
    ignore_link_title: c_int,
) -> *mut Document {
    if dict.is_null() || text.is_null() {
        return ptr::null_mut();
    }
    let text_str = match unsafe { CStr::from_ptr(text) }.to_str() {
        Ok(s) => s,
        Err(_) => return ptr::null_mut(),
    };
    let mut options = MarkdownOptions::default();
    options.ignore_link_title = ignore_link_title != 0;
    let dict = unsafe { &*dict };
    let doc = Document::new_markdown(text_str, options, dict.0.as_ref());
    Box::into_raw(Box::new(doc))
}

/// Enable or disable a single curated rule by its key (the linter struct name,
/// e.g. "SpellCheck", "LongSentences", "RepeatedWords", "AnA"). enabled != 0
/// enables. Returns 0 on success, -1 on error (NULL group/key or invalid UTF-8).
/// Unknown keys are accepted (harper-core stores the override in FlatConfig; it
/// simply never matches a registered rule).
#[no_mangle]
pub extern "C" fn harper_lint_group_set_rule_enabled(
    lint_group: *mut LintGroup,
    key: *const c_char,
    enabled: c_int,
) -> c_int {
    if lint_group.is_null() || key.is_null() {
        return -1;
    }
    let key_str = match unsafe { CStr::from_ptr(key) }.to_str() {
        Ok(s) => s,
        Err(_) => return -1,
    };
    let group = unsafe { &mut *lint_group };
    group.config.set_rule_enabled(key_str, enabled != 0);
    0
}

/// The result is 1 for an enabled rule, 0 for a disabled rule, and -1 for an unknown key or invalid input.
#[no_mangle]
pub extern "C" fn harper_lint_group_rule_state(
    lint_group: *const LintGroup,
    key: *const c_char,
) -> c_int {
    if lint_group.is_null() || key.is_null() {
        return -1;
    }
    let Ok(key) = (unsafe { CStr::from_ptr(key) }).to_str() else {
        return -1;
    };
    let group = unsafe { &*lint_group };
    if !group.iter_keys().any(|registered| registered == key) {
        return -1;
    }
    c_int::from(group.config.is_rule_enabled(key))
}

/// Drops the cached results of a lint group. The rules and their configuration stay.
/// harper-core keeps the results of the last 1000 chunks and 1000 sentences, with one
/// entry for each rule. A full cache uses approximately 100 MB, and its size is fixed.
#[no_mangle]
pub extern "C" fn harper_lint_group_clear_cache(lint_group: *mut LintGroup) {
    if lint_group.is_null() {
        return;
    }
    let group = unsafe { &mut *lint_group };
    let config = group.config.clone();
    // merge_from moves the rules, but not the caches.
    let old = std::mem::replace(group, LintGroup::empty());
    group.merge_from(old);
    group.config = config;
}

/// Frees a lint group created by harper_create_lint_group.
#[no_mangle]
pub extern "C" fn harper_free_lint_group(lint_group: *mut LintGroup) {
    if !lint_group.is_null() {
        unsafe {
            let _ = Box::from_raw(lint_group);
        }
    }
}

/// Gets all lints for a document using a lint group.
/// Returns a pointer to an array of Lint pointers, and sets count to the number of lints.
/// The caller is responsible for freeing both the array and each Lint using harper_free_lints.
/// Returns NULL on invalid input or when the lint count is zero.
#[no_mangle]
pub extern "C" fn harper_get_lints(
    doc: *const Document,
    lint_group: *mut LintGroup,
    count: *mut c_int,
) -> *mut *mut Lint {
    if doc.is_null() || lint_group.is_null() || count.is_null() {
        return ptr::null_mut();
    }

    let doc = unsafe { &*doc };
    let lint_group = unsafe { &mut *lint_group };

    // Keep the same rule and lint order as LintGroup::lint, which flattens this map.
    let mut raw_lints = Vec::new();
    for (rule_key, lints) in lint_group.organized_lints(doc) {
        if lints.is_empty() {
            continue;
        }
        let rule_key: Arc<str> = rule_key.into();
        raw_lints.extend(lints.into_iter().map(|lint| {
            Box::into_raw(Box::new(Lint {
                lint,
                rule_key: Arc::clone(&rule_key),
            }))
        }));
    }
    unsafe {
        *count = raw_lints.len() as c_int;
    }
    // Go does not accept the dangling pointer from an empty boxed slice.
    if raw_lints.is_empty() {
        return ptr::null_mut();
    }
    // Keep the data pointer and count so `harper_free_lints` can free the array.
    Box::into_raw(raw_lints.into_boxed_slice()).cast()
}

/// Frees an array of lints created by harper_get_lints.
#[no_mangle]
pub extern "C" fn harper_free_lints(lints: *mut *mut Lint, count: c_int) {
    if lints.is_null() || count <= 0 {
        return;
    }

    unsafe {
        let lints = Box::from_raw(ptr::slice_from_raw_parts_mut(lints, count as usize));
        for &lint in &*lints {
            if !lint.is_null() {
                let _ = Box::from_raw(lint);
            }
        }
    }
}

/// Gets the message for a lint.
/// Returns a newly allocated string that must be freed by the caller using free().
/// Returns NULL if the lint is NULL or if memory allocation fails.
#[no_mangle]
pub extern "C" fn harper_get_lint_message(lint: *const Lint) -> *mut c_char {
    if lint.is_null() {
        return ptr::null_mut();
    }

    let lint = unsafe { &(*lint).lint };
    let message = lint.message.to_string();

    match CString::new(message) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Gets the kind/category of a lint as a stable string key, e.g. "Spelling",
/// "Capitalization", "Enhancement", "WordChoice", "Style", "Agreement",
/// "Punctuation", "Repetition". This is harper_core::linting::LintKind's
/// to_string_key(), which is stable for the pinned harper-core version (it is
/// the inverse of from_string_key and is used by Harper for config maps), so it
/// is safe to match on from C/Go — far more robust than parsing the message.
/// Returns a newly allocated string that must be freed by the caller using
/// free(). Returns NULL if the lint is NULL or if memory allocation fails.
#[no_mangle]
pub extern "C" fn harper_get_lint_kind(lint: *const Lint) -> *mut c_char {
    if lint.is_null() {
        return ptr::null_mut();
    }

    let lint = unsafe { &(*lint).lint };

    match CString::new(lint.lint_kind.to_string_key()) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Returns the rule key that the lint group uses to enable or disable this rule.
/// The caller must free the string with free(). Returns NULL on error.
#[no_mangle]
pub extern "C" fn harper_get_lint_rule_key(lint: *const Lint) -> *mut c_char {
    if lint.is_null() {
        return ptr::null_mut();
    }

    let lint = unsafe { &*lint };
    match CString::new(lint.rule_key.as_bytes()) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Gets the range of a lint in the document.
/// Sets start and end to -1 if the lint is NULL.
#[no_mangle]
pub extern "C" fn harper_get_lint_range(lint: *const Lint, start: *mut c_int, end: *mut c_int) {
    if lint.is_null() {
        unsafe {
            *start = -1;
            *end = -1;
        }
        return;
    }

    let lint = unsafe { &(*lint).lint };
    unsafe {
        *start = lint.span.start as c_int;
        *end = lint.span.end as c_int;
    }
}

/// Gets the number of suggestions for a lint.
/// Returns -1 if the lint is NULL.
#[no_mangle]
pub extern "C" fn harper_get_suggestion_count(lint: *const Lint) -> c_int {
    if lint.is_null() {
        return -1;
    }

    let lint = unsafe { &(*lint).lint };
    lint.suggestions.len() as c_int
}

/// Gets the text of a specific suggestion for a lint.
/// Returns a newly allocated string that must be freed by the caller using free().
/// Returns NULL if the lint is NULL, the index is out of bounds, or if memory allocation fails.
#[no_mangle]
pub extern "C" fn harper_get_suggestion_text(lint: *const Lint, index: c_int) -> *mut c_char {
    if lint.is_null() || index < 0 {
        return ptr::null_mut();
    }

    let lint = unsafe { &(*lint).lint };

    if index as usize >= lint.suggestions.len() {
        return ptr::null_mut();
    }

    let suggestion = &lint.suggestions[index as usize];

    // Convert the suggestion to a readable string
    let suggestion_text = match suggestion {
        harper_core::linting::Suggestion::ReplaceWith(chars) => {
            format!("Replace with: \"{}\"", chars.iter().collect::<String>())
        }
        harper_core::linting::Suggestion::InsertAfter(chars) => {
            format!("Insert \"{}\"", chars.iter().collect::<String>())
        }
        harper_core::linting::Suggestion::Remove => "Remove error".to_string(),
    };

    match CString::new(suggestion_text) {
        Ok(cstr) => cstr.into_raw(),
        Err(_) => ptr::null_mut(),
    }
}

/// Gets a structured suggestion for a lint, replacing the need to parse the
/// human-readable harper_get_suggestion_text output. Writes the suggestion kind
/// code to *out_kind (0 = ReplaceWith, 1 = InsertAfter, 2 = Remove) and, for
/// ReplaceWith/InsertAfter, a newly allocated payload string (the replacement or
/// the text to insert after the lint range) to *out_text, which the caller must
/// free with free(); for Remove, *out_text is set to NULL. Returns 0 on success,
/// or -1 on error (NULL argument, index out of range, or allocation failure).
#[no_mangle]
pub extern "C" fn harper_get_suggestion(
    lint: *const Lint,
    index: c_int,
    out_kind: *mut c_int,
    out_text: *mut *mut c_char,
) -> c_int {
    if lint.is_null() || out_kind.is_null() || out_text.is_null() || index < 0 {
        return -1;
    }

    let lint = unsafe { &(*lint).lint };
    if index as usize >= lint.suggestions.len() {
        return -1;
    }

    let (kind, text): (c_int, Option<String>) = match &lint.suggestions[index as usize] {
        Suggestion::ReplaceWith(chars) => (0, Some(chars.iter().collect())),
        Suggestion::InsertAfter(chars) => (1, Some(chars.iter().collect())),
        Suggestion::Remove => (2, None),
    };

    let text_ptr = match text {
        Some(s) => match CString::new(s) {
            Ok(cstr) => cstr.into_raw(),
            Err(_) => return -1,
        },
        None => ptr::null_mut(),
    };

    unsafe {
        *out_kind = kind;
        *out_text = text_ptr;
    }
    0
}

#[cfg(test)]
mod tests {
    use super::*;
    use harper_core::linting::Linter;
    use std::ffi::c_void;

    extern "C" {
        fn free(ptr: *mut c_void);
    }

    #[test]
    fn dictionary_words_gives_each_word_on_one_line() {
        assert!(harper_get_dictionary_words(ptr::null()).is_null());

        let dict = harper_create_merged_dict(ptr::null());
        let word_count = unsafe { &*dict }.0.words_iter().count();
        let raw = harper_get_dictionary_words(dict);
        harper_free_merged_dict(dict);
        assert!(!raw.is_null());
        let words = unsafe { CStr::from_ptr(raw) }.to_str().unwrap().to_owned();
        unsafe { free(raw.cast()) };

        assert!(words.ends_with('\n'));
        assert_eq!(words.lines().count(), word_count);
        assert!(words.lines().any(|word| word == "tomorrow"));
        assert!(words.lines().any(|word| word == "Taipei"));
        assert!(words.lines().all(|word| !word.is_empty()));
    }

    #[test]
    fn dictionary_words_skips_a_word_with_a_nul_character() {
        let path = std::env::temp_dir().join("harper-c-nul-word-dictionary.txt");
        std::fs::write(&path, "qwzxflorp\nqwzx\0nul\n").unwrap();
        let c_path = CString::new(path.to_str().unwrap()).unwrap();
        let dict = harper_create_merged_dict(c_path.as_ptr());
        std::fs::remove_file(&path).unwrap();
        assert!(unsafe { &*dict }
            .0
            .words_iter()
            .any(|word| word.contains(&'\0')));

        let raw = harper_get_dictionary_words(dict);
        harper_free_merged_dict(dict);
        assert!(!raw.is_null());
        let words = unsafe { CStr::from_ptr(raw) }.to_str().unwrap().to_owned();
        unsafe { free(raw.cast()) };

        assert!(words.lines().any(|word| word == "qwzxflorp"));
        assert!(words.lines().any(|word| word == "tomorrow"));
        assert!(!words
            .lines()
            .any(|word| word.starts_with("qwzx") && word != "qwzxflorp"));
    }

    #[test]
    fn get_lints_returns_null_and_zero_for_clean_text() {
        let doc = Document::new_plain_english_curated("The dog ran home.");
        let group = harper_create_lint_group();
        assert!(!group.is_null());

        let mut count = -1;
        let lints = harper_get_lints(&doc, group, &mut count);
        harper_free_lints(lints, count);
        harper_free_lint_group(group);

        assert_eq!(count, 0);
        assert!(lints.is_null(), "a clean document must return NULL");
    }

    #[test]
    fn clear_cache_keeps_rules_configuration_and_lints() {
        harper_lint_group_clear_cache(ptr::null_mut());

        let group = harper_create_lint_group_with_dialect(1);
        let key = CString::new("AnA").unwrap();
        assert_eq!(harper_lint_group_set_rule_enabled(group, key.as_ptr(), 0), 0);
        let docs = [
            "He go to a apple, and i recieve it.",
            "The color of a apple. Its a nice day, isnt it?",
        ]
        .map(Document::new_plain_english_curated);

        let state = |group: *mut LintGroup| {
            let group = unsafe { &mut *group };
            let rules: Vec<(String, bool)> = group
                .iter_keys()
                .map(|key| (key.to_owned(), group.config.is_rule_enabled(key)))
                .collect();
            (rules, docs.each_ref().map(|doc| group.organized_lints(doc)))
        };
        let before = state(group);
        assert!(before.1.iter().all(|lints| lints.values().any(|l| !l.is_empty())));
        harper_lint_group_clear_cache(group);
        let after = state(group);
        harper_free_lint_group(group);

        assert_eq!(before, after);
        assert!(after.0.contains(&("AnA".to_owned(), false)));
    }

    #[test]
    fn get_lints_returns_owned_lints_with_rule_keys_in_group_order() {
        let doc = Document::new_plain_english_curated("He go to a apple.");
        let group = harper_create_lint_group();
        assert!(!group.is_null());

        // Only this test has access to the group.
        let (expected_lints, expected_keys): (Vec<_>, Vec<_>) = unsafe {
            let group = &mut *group;
            let organized = group.organized_lints(&doc);
            group
                .lint(&doc)
                .into_iter()
                .map(|lint| {
                    let mut matching_rules =
                        organized.iter().filter(|(_, lints)| lints.contains(&lint));
                    let (key, _) = matching_rules.next().expect("lint must have a rule key");
                    assert!(matching_rules.next().is_none(), "fixture lint is ambiguous");
                    (lint, key.clone())
                })
                .unzip()
        };
        assert!(expected_keys.iter().any(|key| key == "AnA"));
        assert!(expected_keys
            .iter()
            .any(|key| key == "PronounVerbAgreement"));

        let mut count = -1;
        let lints = harper_get_lints(&doc, group, &mut count);
        harper_free_lint_group(group);
        assert!(!lints.is_null());
        assert_eq!(count as usize, expected_lints.len());

        let lint_slice = unsafe { std::slice::from_raw_parts(lints, expected_lints.len()) };
        for ((&lint, expected_lint), expected_key) in
            lint_slice.iter().zip(expected_lints).zip(expected_keys)
        {
            assert!(!lint.is_null());
            assert_eq!(unsafe { &(*lint).lint }, &expected_lint);
            let key = harper_get_lint_rule_key(lint);
            assert!(!key.is_null());
            let actual_key = unsafe { CStr::from_ptr(key).to_owned() };
            unsafe { free(key.cast()) };
            assert_eq!(actual_key.to_bytes(), expected_key.as_bytes());
        }

        harper_free_lints(lints, count);
    }
}
