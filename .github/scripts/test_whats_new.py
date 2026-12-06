import unittest

from whats_new import section


class ReleaseNotesTest(unittest.TestCase):
    def test_exact_section(self):
        doc = "# History\n## v1.2.10\n- Newer\n## v1.2.1\n- Useful\n\n## v1.2.0\n- Older\n"
        self.assertEqual(section(doc, "v1.2.1"), "- Useful")

    def test_missing_or_empty_rejected(self):
        for doc in ("## v1.2.10\n- Newer", "## v1.2.1\n## v1.2.0\n- Older"):
            with self.subTest(doc=doc), self.assertRaisesRegex(ValueError, "Add What's New"):
                section(doc, "v1.2.1")

    def test_overlong_summary_rejected(self):
        with self.assertRaisesRegex(ValueError, "240 characters"):
            section("## v1.0.0\n- " + "x" * 241, "v1.0.0")
