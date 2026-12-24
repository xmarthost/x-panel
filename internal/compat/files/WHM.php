<?php
// Installed by "xpanel compat on". Top and bottom of plugin pages for
// administrators. Written for xPanel.

require_once __DIR__ . '/cpanel.php';

class WHM
{
    public static function getHeaderString($title = '', $skip = 0, $nosupport = 0)
    {
        return xpanel_page_top($title);
    }

    public static function getFooterString()
    {
        return "\n</main></body></html>\n";
    }

    public static function header($title = '', $skip = 0, $nosupport = 0)
    {
        echo self::getHeaderString($title);
    }

    public static function footer()
    {
        echo self::getFooterString();
    }
}
