import json
import os
import sys
import traceback


RESULT_PREFIX = "__ABGI_MYS_RESULT__"


def merge_stoken_cookie(cookie, stuid, stoken, mid=None):
    fields = {}
    order = []
    for raw_field in cookie.split(';'):
        key, separator, value = raw_field.strip().partition('=')
        if not separator or not key:
            continue
        if key not in fields:
            order.append(key)
        fields[key] = value

    overrides = {'stuid': stuid, 'stoken': stoken}
    if mid is not None:
        overrides['mid'] = mid
    for key, value in overrides.items():
        if key not in fields:
            order.append(key)
        fields[key] = value
    return ';'.join(f'{key}={fields[key]}' for key in order)


def install_compatibility_patch(login):
    def get_stoken_cookie():
        account = login.config.config['account']
        mid = None
        if login.require_mid():
            mid = account.get('mid')
            if not mid:
                login.log.error('v2_stoken 需要 mid 参数')
                raise login.CookieError('cookie require mid parament')
        return merge_stoken_cookie(
            account.get('cookie', ''),
            account.get('stuid', ''),
            account.get('stoken', ''),
            mid,
        )

    login.get_stoken_cookie = get_stoken_cookie


def emit_result(status, message):
    print(RESULT_PREFIX + json.dumps(
        {'status': status, 'message': message or ''},
        ensure_ascii=False,
        separators=(',', ':'),
    ), flush=True)


def main():
    if len(sys.argv) != 3:
        raise RuntimeError('usage: runner.py <MihoyoBBSTools dir> <account config>')

    tool_dir = os.path.abspath(sys.argv[1])
    config_path = os.path.abspath(sys.argv[2])
    sys.path.insert(0, tool_dir)

    import config
    import login
    import main as mihoyo_main
    from error import CookieError, StokenError

    config.config_Path = config_path
    install_compatibility_patch(login)

    try:
        status, message = mihoyo_main.main()
    except CookieError as error:
        status = 1
        message = str(error)
    except StokenError as error:
        status = 1
        message = str(error)
    except Exception as error:
        traceback.print_exc()
        emit_result(1, str(error))
        return 1

    emit_result(status, message)
    return 0


if __name__ == '__main__':
    sys.exit(main())
