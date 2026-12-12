import unittest

from MysSignIn.mihoyo_account_runner import merge_stoken_cookie


class MergeStokenCookieTest(unittest.TestCase):
    def test_merges_and_overrides_auth_fields(self):
        cookie = (
            "ltoken=ltoken==;ltuid=old-uid;cookie_token=cookie=.token=;"
            "account_id=old-uid;mid=old-mid;stuid=old-uid;stoken=old-token"
        )
        result = merge_stoken_cookie(cookie, "new-uid", "v2-stoken=.CAE=", "new-mid")
        parsed = [field.partition("=") for field in result.split(";")]
        fields = {key: value for key, _, value in parsed}
        keys = [key for key, _, _ in parsed]
        self.assertEqual(fields["cookie_token"], "cookie=.token=")
        self.assertEqual(fields["stuid"], "new-uid")
        self.assertEqual(fields["stoken"], "v2-stoken=.CAE=")
        self.assertEqual(fields["mid"], "new-mid")
        self.assertEqual(keys.count("stuid"), 1)
        self.assertEqual(keys.count("stoken"), 1)

    def test_keeps_existing_mid_when_no_override_is_needed(self):
        result = merge_stoken_cookie("cookie_token=value;mid=existing", "uid", "legacy-token")
        self.assertIn("mid=existing", result)


if __name__ == "__main__":
    unittest.main()
